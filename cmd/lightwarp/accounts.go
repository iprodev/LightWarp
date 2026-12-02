package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"text/tabwriter"
	"time"

	"github.com/iprodev/LightWarp/internal/warp"
)

func openStore(cfgPath, dataOverride string) (*warp.Store, error) {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return nil, err
	}
	dir := cfg.DataDir
	if dataOverride != "" {
		dir = dataOverride
	}
	return warp.OpenStore(dir)
}

func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

func cmdRegister(args []string) error {
	fs, cfgPath := flagSet("register")
	n := fs.Int("n", 1, "number of accounts to register")
	license := fs.String("license", "", "WARP+ license key to apply to the new accounts")
	data := fs.String("data", "", "data directory (overrides config)")
	delay := fs.Duration("delay", 3*time.Second, "pause between registrations")
	wait := fs.Duration("rate-limit-wait", 5*time.Minute, "wait after HTTP 429 (0 = stop instead)")
	parse(fs, args)

	store, err := openStore(*cfgPath, *data)
	if err != nil {
		return err
	}
	ctx, cancel := interruptible()
	defer cancel()
	client := warp.NewClient(nil)
	done := 0
	for done < *n {
		a, err := client.Register(ctx)
		if errors.Is(err, warp.ErrRateLimited) {
			if *wait <= 0 {
				return fmt.Errorf("%w after %d account(s)", err, done)
			}
			fmt.Fprintf(os.Stderr, "Cloudflare rate limit reached after %d account(s); waiting %v (Ctrl+C to stop)...\n", done, *wait)
			select {
			case <-time.After(*wait):
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if err != nil {
			return fmt.Errorf("registration %d: %w", done+1, err)
		}
		if *license != "" {
			if err := client.ApplyLicense(ctx, a, *license); err != nil {
				fmt.Fprintf(os.Stderr, "warning: license not applied to %s: %v\n", a.Short(), err)
			}
		}
		if err := store.Add(a); err != nil {
			return err
		}
		done++
		fmt.Printf("registered %d/%d  id=%s  type=%s  v4=%s  v6=%s\n", done, *n, a.ID, a.AccountType, a.AddressV4, a.AddressV6)
		if done < *n {
			select {
			case <-time.After(*delay):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	fmt.Printf("saved to %s (%d accounts total)\n", store.Path(), len(store.All()))
	return nil
}

func cmdImport(args []string) error {
	fs, cfgPath := flagSet("import")
	data := fs.String("data", "", "data directory (overrides config)")
	files := parse(fs, args)
	if len(files) == 0 {
		return errors.New("usage: lightwarp import FILE...")
	}
	store, err := openStore(*cfgPath, *data)
	if err != nil {
		return err
	}
	ctx, cancel := interruptible()
	defer cancel()
	client := warp.NewClient(nil)
	total := 0
	for _, f := range files {
		accs, err := warp.ImportFile(ctx, f, client)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		if err := store.Add(accs...); err != nil {
			return err
		}
		for _, a := range accs {
			fmt.Printf("imported %s from %s (v4=%s)\n", a.Short(), f, a.AddressV4)
		}
		total += len(accs)
	}
	fmt.Printf("%d account(s) imported into %s\n", total, store.Path())
	return nil
}

func cmdAccounts(args []string) error {
	fs, cfgPath := flagSet("accounts")
	data := fs.String("data", "", "data directory (overrides config)")
	parse(fs, args)
	store, err := openStore(*cfgPath, *data)
	if err != nil {
		return err
	}
	all := store.All()
	if len(all) == 0 {
		fmt.Println("no accounts yet; run `lightwarp register -n 4` or just `lightwarp run`")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tID\tTYPE\tWARP+\tSOURCE\tIPv4\tENDPOINT\tCREATED\tDISABLED")
	for i, a := range all {
		typ := a.AccountType
		if typ == "" {
			typ = "-"
		}
		ep := a.Endpoint
		if ep == "" {
			ep = "-"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%v\t%s\t%s\t%s\t%s\t%v\n", i+1, a.Short(), typ, a.WarpPlus, a.Source,
			a.AddressV4, ep, a.CreatedAt.Format("2006-01-02"), a.Disabled)
	}
	return tw.Flush()
}

func cmdLicense(args []string) error {
	fs, cfgPath := flagSet("license")
	data := fs.String("data", "", "data directory (overrides config)")
	pos := parse(fs, args)
	if len(pos) != 2 {
		return errors.New("usage: lightwarp license REF KEY   (REF = account number or id)")
	}
	store, err := openStore(*cfgPath, *data)
	if err != nil {
		return err
	}
	a, _, err := store.Find(pos[0])
	if err != nil {
		return err
	}
	ctx, cancel := interruptible()
	defer cancel()
	if err := warp.NewClient(nil).ApplyLicense(ctx, a, pos[1]); err != nil {
		return err
	}
	if err := store.Save(); err != nil {
		return err
	}
	fmt.Printf("account %s is now %s (warp_plus=%v); restart the pool to use it\n", a.Short(), a.AccountType, a.WarpPlus)
	return nil
}

func cmdRemove(args []string) error {
	fs, cfgPath := flagSet("remove")
	data := fs.String("data", "", "data directory (overrides config)")
	del := fs.Bool("delete", false, "also unregister the device at Cloudflare")
	pos := parse(fs, args)
	if len(pos) != 1 {
		return errors.New("usage: lightwarp remove REF [--delete]")
	}
	store, err := openStore(*cfgPath, *data)
	if err != nil {
		return err
	}
	a, _, err := store.Find(pos[0])
	if err != nil {
		return err
	}
	if *del {
		ctx, cancel := interruptible()
		defer cancel()
		if err := warp.NewClient(nil).Delete(ctx, a); err != nil {
			return fmt.Errorf("unregister: %w", err)
		}
	}
	if err := store.Remove(a); err != nil {
		return err
	}
	fmt.Printf("removed %s\n", a.Short())
	return nil
}

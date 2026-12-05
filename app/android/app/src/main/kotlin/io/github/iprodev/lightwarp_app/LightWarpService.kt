package io.github.iprodev.lightwarp_app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.IpPrefix
import android.net.LocalSocket
import android.net.LocalSocketAddress
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.ParcelFileDescriptor
import java.io.File
import java.io.IOException
import java.net.InetAddress
import kotlin.concurrent.thread

/**
 * Runs the LightWarp engine (the Go binary shipped as liblightwarp.so) and,
 * when asked, the VPN: a TUN device whose file descriptor is handed to the
 * engine over a unix socket. The engine sends every connection of the phone
 * through its WARP tunnels. The app itself is left out of the VPN, so the
 * engine's own traffic to Cloudflare goes straight out.
 */
class LightWarpService : VpnService() {

    enum class Vpn { OFF, CONNECTING, ON }

    companion object {
        const val ACTION_ENGINE = "io.github.iprodev.lightwarp.ENGINE"
        const val ACTION_CONNECT = "io.github.iprodev.lightwarp.CONNECT"
        const val ACTION_DISCONNECT = "io.github.iprodev.lightwarp.DISCONNECT"
        const val ACTION_STOP = "io.github.iprodev.lightwarp.STOP"
        const val EXTRA_CONFIG = "config"

        private const val CHANNEL = "lightwarp"
        private const val NOTIFICATION = 1
        private const val MTU = 1500

        private val lock = Any()
        private var process: Process? = null
        // Process.isAlive needs API 26; the waiter thread keeps this instead.
        @Volatile private var alive = false
        private val tail = ArrayDeque<String>()

        @Volatile var vpn = Vpn.OFF
            private set
        @Volatile var vpnError = ""
            private set

        /** Called on the main thread: "exited" when the engine stops on its own, "vpn" on VPN changes. */
        var listener: ((String, Any?) -> Unit)? = null

        private val main = Handler(Looper.getMainLooper())

        private fun emit(event: String, arg: Any?) = main.post { listener?.invoke(event, arg) }

        fun binary(context: Context) = File(context.applicationInfo.nativeLibraryDir, "liblightwarp.so").path

        fun isRunning() = alive

        fun lastError() = synchronized(lock) { tail.joinToString("\n") }

        fun send(context: Context, action: String, config: String? = null) {
            val i = Intent(context, LightWarpService::class.java).setAction(action)
            if (config != null) i.putExtra(EXTRA_CONFIG, config)
            if (action == ACTION_STOP || action == ACTION_DISCONNECT) {
                context.startService(i)
            } else if (Build.VERSION.SDK_INT >= 26) {
                context.startForegroundService(i)
            } else {
                context.startService(i)
            }
        }
    }

    private var tun: ParcelFileDescriptor? = null
    private var control: LocalSocket? = null
    @Volatile private var wantVpn = false
    @Volatile private var stopping = false
    private var config: String? = null

    private val socketPath get() = File(noBackupFilesDir, "vpn.sock").path

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val prefs = getSharedPreferences("engine", MODE_PRIVATE)
        intent?.getStringExtra(EXTRA_CONFIG)?.let {
            config = it
            prefs.edit().putString(EXTRA_CONFIG, it).apply()
        }
        if (config == null) config = prefs.getString(EXTRA_CONFIG, null)
        when (intent?.action) {
            ACTION_STOP -> {
                stopAll()
                return START_NOT_STICKY
            }
            ACTION_DISCONNECT -> {
                wantVpn = false
                closeVpn()
                setVpn(Vpn.OFF)
                if (isRunning()) foreground() else stopAll()
                return START_NOT_STICKY
            }
            ACTION_CONNECT, VpnService.SERVICE_INTERFACE -> {
                foreground()
                wantVpn = true
                setVpn(Vpn.CONNECTING)
                thread(name = "lightwarp-connect") { connect() }
            }
            else -> {
                foreground()
                thread(name = "lightwarp-engine") {
                    try {
                        startEngine()
                    } catch (e: Exception) {
                        synchronized(lock) { tail.addLast(e.message ?: e.toString()) }
                        emit("exited", null)
                    }
                }
            }
        }
        return START_NOT_STICKY
    }

    override fun onRevoke() {
        // Another VPN took over, or the user turned ours off in Settings.
        wantVpn = false
        closeVpn()
        setVpn(Vpn.OFF)
        if (!isRunning()) stopAll() else foreground()
    }

    override fun onDestroy() {
        wantVpn = false
        closeVpn()
        stopEngine()
        setVpn(Vpn.OFF)
        super.onDestroy()
    }

    // --- engine ----------------------------------------------------------------

    private fun startEngine() {
        // An engine that is still shutting down must be gone before a new one
        // takes the same ports.
        val until = System.currentTimeMillis() + 8000
        while (alive && synchronized(lock) { process == null } && System.currentTimeMillis() < until) {
            Thread.sleep(100)
        }
        synchronized(lock) {
            if (alive && process != null) return
            val cfg = config ?: throw IOException("no configuration file")
            tail.clear()
            stopping = false
            val pb = ProcessBuilder(binary(this), "run", "-c", cfg, "--vpn-socket", socketPath)
                .directory(File(cfg).parentFile)
                .redirectErrorStream(true)
            pb.environment()["LIGHTWARP_SUPERVISOR"] = "app"
            val p = pb.start()
            process = p
            alive = true
            thread(name = "lightwarp-log") {
                try {
                    p.inputStream.bufferedReader().forEachLine { line ->
                        synchronized(lock) {
                            tail.addLast(line)
                            while (tail.size > 30) tail.removeFirst()
                        }
                    }
                } catch (_: IOException) {
                }
            }
            thread(name = "lightwarp-wait") {
                p.waitFor()
                val mine = synchronized(lock) {
                    if (process === p) {
                        process = null
                        alive = false
                        true
                    } else false
                }
                if (mine && !stopping) {
                    emit("exited", null)
                    main.post {
                        wantVpn = false
                        closeVpn()
                        setVpn(Vpn.OFF)
                        stopAll()
                    }
                }
            }
        }
    }

    private fun stopEngine() {
        val p = synchronized(lock) {
            stopping = true
            val p = process
            process = null
            p
        } ?: return
        p.destroy() // SIGTERM: the engine closes its tunnels
        thread(name = "lightwarp-kill") {
            val done = Thread { p.waitFor() }.apply { start() }
            done.join(5000)
            if (done.isAlive && Build.VERSION.SDK_INT >= 26) p.destroyForcibly()
            done.join(2000)
            alive = false
        }
    }

    private fun stopAll() {
        wantVpn = false
        closeVpn()
        stopEngine()
        setVpn(Vpn.OFF)
        if (Build.VERSION.SDK_INT >= 24) stopForeground(STOP_FOREGROUND_REMOVE) else @Suppress("DEPRECATION") stopForeground(true)
        stopSelf()
    }

    // --- VPN -------------------------------------------------------------------

    private fun connect() {
        try {
            startEngine()
            val fd = synchronized(this) {
                tun ?: establish().also { tun = it }
            }
            handOver(fd)
            setVpn(Vpn.ON)
        } catch (e: Exception) {
            vpnError = e.message ?: e.toString()
            wantVpn = false
            closeVpn()
            setVpn(Vpn.OFF)
            emit("vpnError", vpnError)
            main.post { if (!isRunning()) stopAll() else foreground() }
        }
    }

    private fun establish(): ParcelFileDescriptor {
        val b = Builder()
            .setSession("LightWarp")
            .setMtu(MTU)
            .addAddress("172.19.0.1", 30)
            .addRoute("0.0.0.0", 0)
            .addAddress("fdfe:dcba:9876::1", 126)
            .addRoute("::", 0)
            .addDnsServer("1.1.1.1")
            .addDnsServer("1.0.0.1")
            .addDnsServer("2606:4700:4700::1111")
            .addDisallowedApplication(packageName)
            .setConfigureIntent(openApp())
        if (Build.VERSION.SDK_INT >= 29) b.setMetered(false)
        if (Build.VERSION.SDK_INT >= 33) {
            // The local network stays reachable (printers, the router, LAN proxies).
            for ((ip, len) in listOf("10.0.0.0" to 8, "172.16.0.0" to 12, "192.168.0.0" to 16, "169.254.0.0" to 16)) {
                b.excludeRoute(IpPrefix(InetAddress.getByName(ip), len))
            }
        }
        return b.establish() ?: throw IOException("Android did not allow the VPN (permission missing)")
    }

    private class Refused(message: String) : IOException(message)

    /** Sends the TUN descriptor to the engine and waits for "ok". */
    private fun handOver(fd: ParcelFileDescriptor) {
        val deadline = System.currentTimeMillis() + 30_000
        var last: IOException? = null
        while (System.currentTimeMillis() < deadline && wantVpn) {
            if (!isRunning()) throw IOException(lastError().ifEmpty { "the engine stopped" })
            val s = LocalSocket()
            try {
                // Fails until the engine has opened the socket.
                s.connect(LocalSocketAddress(socketPath, LocalSocketAddress.Namespace.FILESYSTEM))
            } catch (e: IOException) {
                last = e
                try { s.close() } catch (_: IOException) {}
                Thread.sleep(300)
                continue
            }
            try {
                s.setFileDescriptorsForSend(arrayOf(fd.fileDescriptor))
                s.outputStream.write("mtu=$MTU".toByteArray())
                s.setFileDescriptorsForSend(null)
                val reply = readLine(s)
                if (reply != "ok") throw Refused(reply.removePrefix("error: ").ifEmpty { "the engine refused the VPN" })
            } catch (e: IOException) {
                try { s.close() } catch (_: IOException) {}
                throw e
            }
            synchronized(this) { control = s }
            watch(s)
            return
        }
        throw last ?: IOException("the engine did not answer")
    }

    private fun readLine(s: LocalSocket): String {
        val sb = StringBuilder()
        val inp = s.inputStream
        while (true) {
            val c = inp.read()
            if (c < 0 || c == '\n'.code) break
            sb.append(c.toChar())
        }
        return sb.toString()
    }

    /** Reconnects when the engine restarts; tears down when it stops. */
    private fun watch(s: LocalSocket) = thread(name = "lightwarp-vpn") {
        try {
            while (s.inputStream.read() >= 0) { /* nothing is sent */ }
        } catch (_: IOException) {
        }
        val current = synchronized(this) { control === s }
        if (!current || !wantVpn) return@thread
        synchronized(this) { control = null }
        setVpn(Vpn.CONNECTING)
        // The engine restarted in place (new settings): give it the device again.
        Thread.sleep(500)
        connect()
    }

    private fun closeVpn() {
        synchronized(this) {
            try { control?.close() } catch (_: IOException) {}
            control = null
            try { tun?.close() } catch (_: IOException) {}
            tun = null
        }
    }

    private fun setVpn(v: Vpn) {
        if (vpn == v) return
        vpn = v
        emit("vpn", v.name.lowercase())
        if (process != null || v != Vpn.OFF) main.post { notifyState() }
    }

    // --- notification ------------------------------------------------------------

    private fun openApp(): PendingIntent = PendingIntent.getActivity(
        this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
    )

    private fun notification(): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= 26 && nm.getNotificationChannel(CHANNEL) == null) {
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL, getString(R.string.channel_name), NotificationManager.IMPORTANCE_LOW)
                    .apply { setShowBadge(false) }
            )
        }
        val stop = PendingIntent.getService(
            this, 1, Intent(this, LightWarpService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val text = when (vpn) {
            Vpn.ON -> R.string.state_connected
            Vpn.CONNECTING -> R.string.state_connecting
            Vpn.OFF -> R.string.state_proxy
        }
        val b = if (Build.VERSION.SDK_INT >= 26) Notification.Builder(this, CHANNEL)
        else @Suppress("DEPRECATION") Notification.Builder(this)
        return b.setSmallIcon(R.drawable.ic_stat_lightwarp)
            .setContentTitle("LightWarp")
            .setContentText(getString(text))
            .setContentIntent(openApp())
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null, getString(R.string.action_stop), stop).build())
            .build()
    }

    private fun foreground() {
        val n = notification()
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(NOTIFICATION, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIFICATION, n)
        }
    }

    private fun notifyState() {
        try {
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification())
        } catch (_: SecurityException) {
        }
    }
}

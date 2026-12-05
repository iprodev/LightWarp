package io.github.iprodev.lightwarp_app

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    private var channel: MethodChannel? = null
    private var pendingPrepare: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val ch = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "lightwarp/engine")
        channel = ch
        LightWarpService.listener = { event, arg -> ch.invokeMethod(event, arg) }
        ch.setMethodCallHandler { call, result ->
            when (call.method) {
                "binaryPath" -> result.success(LightWarpService.binary(this))
                "start" -> {
                    LightWarpService.send(this, LightWarpService.ACTION_ENGINE, call.argument<String>("config"))
                    result.success(null)
                }
                "stop" -> {
                    LightWarpService.send(this, LightWarpService.ACTION_STOP)
                    result.success(null)
                }
                "isRunning" -> result.success(LightWarpService.isRunning())
                "lastError" -> result.success(LightWarpService.lastError())
                "vpnPrepare" -> prepare(result)
                "connect" -> {
                    LightWarpService.send(this, LightWarpService.ACTION_CONNECT, call.argument<String>("config"))
                    result.success(null)
                }
                "disconnect" -> {
                    LightWarpService.send(this, LightWarpService.ACTION_DISCONNECT)
                    result.success(null)
                }
                "vpnState" -> result.success(LightWarpService.vpn.name.lowercase())
                "vpnError" -> result.success(LightWarpService.vpnError)
                else -> result.notImplemented()
            }
        }
    }

    override fun cleanUpFlutterEngine(flutterEngine: FlutterEngine) {
        LightWarpService.listener = null
        channel = null
        super.cleanUpFlutterEngine(flutterEngine)
    }

    /** Asks for the VPN permission (once) and for notifications on Android 13+. */
    private fun prepare(result: MethodChannel.Result) {
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQ_NOTIFY)
        }
        val intent = VpnService.prepare(this)
        if (intent == null) {
            result.success(true)
            return
        }
        pendingPrepare?.success(false)
        pendingPrepare = result
        startActivityForResult(intent, REQ_VPN)
    }

    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == REQ_VPN) {
            pendingPrepare?.success(resultCode == RESULT_OK)
            pendingPrepare = null
        }
    }

    companion object {
        private const val REQ_VPN = 7001
        private const val REQ_NOTIFY = 7002
    }
}

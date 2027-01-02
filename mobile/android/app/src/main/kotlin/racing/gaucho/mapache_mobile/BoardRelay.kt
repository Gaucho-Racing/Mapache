package racing.gaucho.mapache_mobile

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodChannel
import java.io.IOException
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import kotlin.concurrent.thread

/**
 * Carries one connection from a loopback port to a board on a Wi-Fi without
 * internet. Android routes the app's own sockets over mobile data then, which
 * uploads need, so only a socket bound to the Wi-Fi reaches the board.
 */
class BoardRelay(private val context: Context) {
    fun register(messenger: BinaryMessenger) {
        MethodChannel(messenger, "mapache/board_relay").setMethodCallHandler { call, result ->
            when (call.method) {
                "open" -> {
                    val host = call.argument<String>("host")
                    val port = call.argument<Int>("port")
                    if (host == null || port == null) {
                        result.error("bad_arguments", "host and port are required", null)
                    } else {
                        try {
                            result.success(open(host, port))
                        } catch (e: IOException) {
                            result.error("unavailable", e.message, null)
                        }
                    }
                }
                else -> result.notImplemented()
            }
        }
    }

    /** The loopback port to connect to, or null when no Wi-Fi leads to [host]. */
    private fun open(host: String, port: Int): Int? {
        if (!IPV4.matches(host)) return null
        val network = wifiTo(InetAddress.getByName(host)) ?: return null
        val server = ServerSocket(0, 1, InetAddress.getLoopbackAddress())
        server.soTimeout = ACCEPT_TIMEOUT_MS
        thread(name = "board-relay", isDaemon = true) { relay(server, network, host, port) }
        return server.localPort
    }

    @Suppress("DEPRECATION")
    private fun wifiTo(address: InetAddress): Network? {
        val connectivity = context.getSystemService(ConnectivityManager::class.java) ?: return null
        return connectivity.allNetworks.firstOrNull { network ->
            connectivity.getNetworkCapabilities(network)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true &&
                connectivity.getLinkProperties(network)?.routes.orEmpty().any { !it.isDefaultRoute && it.matches(address) }
        }
    }

    private fun relay(server: ServerSocket, network: Network, host: String, port: Int) {
        try {
            server.use { it.accept() }.use { app ->
                network.socketFactory.createSocket().use { board ->
                    board.connect(InetSocketAddress(host, port), CONNECT_TIMEOUT_MS)
                    board.tcpNoDelay = true
                    thread(name = "board-relay-out", isDaemon = true) { pump(app, board) }
                    pump(board, app)
                }
            }
        } catch (_: IOException) {
            // The app sees its side close and connects again.
        }
    }

    /** Copies until either side closes, then closes both so the other direction ends too. */
    private fun pump(from: Socket, to: Socket) {
        try {
            from.getInputStream().copyTo(to.getOutputStream())
        } catch (_: IOException) {
        } finally {
            runCatching { from.close() }
            runCatching { to.close() }
        }
    }

    private companion object {
        const val ACCEPT_TIMEOUT_MS = 10_000
        const val CONNECT_TIMEOUT_MS = 5_000
        val IPV4 = Regex("""\d{1,3}(\.\d{1,3}){3}""")
    }
}

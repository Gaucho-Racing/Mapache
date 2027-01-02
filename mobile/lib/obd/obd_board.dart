import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';

/// The WebSocket to the Apex GPS board, whose Wi-Fi the phone joins and which
/// passes lines to and from the OBD board. Reconnects until closed.
class ObdBoard {
  ObdBoard({required this.url, required this.onLine, required this.onConnected, required this.onDisconnected});

  static const _relay = MethodChannel('mapache/board_relay');
  static const _connectTimeout = Duration(seconds: 6);
  static const _retryEvery = Duration(seconds: 2);

  /// The board sends its status every second, so silence means it is gone.
  static const _silence = Duration(seconds: 5);

  final Uri url;
  final void Function(String line) onLine;
  final void Function() onConnected;
  final void Function() onDisconnected;

  WebSocket? _socket;
  Timer? _retry;
  Timer? _watchdog;
  bool _closed = false;

  void start() => unawaited(_connect());

  void send(String line) => _socket?.add('$line\n');

  Future<void> close() async {
    _closed = true;
    _retry?.cancel();
    _watchdog?.cancel();
    final socket = _socket;
    _socket = null;
    await socket?.close().timeout(const Duration(seconds: 1), onTimeout: () {});
  }

  Future<void> _connect() async {
    final client = HttpClient()..connectionTimeout = _connectTimeout;
    try {
      final socket = await WebSocket.connect(
        (await _route()).toString(),
        customClient: client,
      ).timeout(_connectTimeout, onTimeout: () => throw const SocketException('The board did not answer'));
      if (_closed) {
        await socket.close();
        return;
      }
      _socket = socket;
      socket.listen(
        _onMessage,
        onError: (Object _) => _dropped(socket),
        onDone: () => _dropped(socket),
        cancelOnError: true,
      );
      _watch(socket);
      onConnected();
    } on Exception {
      client.close(force: true);
      _scheduleRetry();
    }
  }

  /// Android keeps the internet on mobile data while on a Wi-Fi without any,
  /// and then reaches the board only through a socket bound to that Wi-Fi.
  Future<Uri> _route() async {
    if (!Platform.isAndroid) return url;
    final port = await _relay.invokeMethod<int>('open', {'host': url.host, 'port': url.port});
    return port == null ? url : url.replace(host: InternetAddress.loopbackIPv4.address, port: port);
  }

  void _onMessage(dynamic message) {
    final socket = _socket;
    if (socket == null) return;
    _watch(socket);
    final text = message is String ? message : utf8.decode(message as List<int>, allowMalformed: true);
    for (final line in const LineSplitter().convert(text)) {
      if (line.isNotEmpty) onLine(line);
    }
  }

  void _watch(WebSocket socket) {
    _watchdog?.cancel();
    _watchdog = Timer(_silence, () => _dropped(socket));
  }

  void _dropped(WebSocket socket) {
    if (!identical(_socket, socket)) return;
    _socket = null;
    _watchdog?.cancel();
    unawaited(socket.close().catchError((Object _) {}));
    onDisconnected();
    _scheduleRetry();
  }

  void _scheduleRetry() {
    if (_closed) return;
    _retry?.cancel();
    _retry = Timer(_retryEvery, () => unawaited(_connect()));
  }
}

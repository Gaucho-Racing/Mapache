import 'dart:async';
import 'dart:math';

import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../providers.dart';
import '../telemetry/backlog.dart';
import '../telemetry/recorder.dart';
import '../video/video_uploads.dart';
import 'gateway.dart';

class NetworkState {
  const NetworkState({required this.online, required this.since, this.checking = false, this.checkedAt});

  final bool online;

  /// When the phone last went online or offline.
  final DateTime since;
  final bool checking;
  final DateTime? checkedAt;
}

/// Whether Mapache can be reached. The phone's network interfaces say when
/// the connection is plainly gone; otherwise only an answer from Mapache
/// counts, from a check of its own or from any request the app makes, since a
/// network can be up with nothing behind it. Coming back online restarts
/// every upload at once instead of waiting out its backoff.
class NetworkMonitor extends Notifier<NetworkState> {
  static const _onlineEvery = Duration(seconds: 60);
  static const _offlineMax = Duration(seconds: 30);

  Timer? _timer;
  Future<void>? _check;
  int _failures = 0;

  @override
  NetworkState build() {
    final reachability = ref.watch(reachabilityProvider);
    final changes = reachability.changes.listen(_set);
    final interfaces = Connectivity().onConnectivityChanged.listen(_onInterfaces);
    final lifecycle = AppLifecycleListener(onResume: () => unawaited(check()));
    ref.onDispose(() {
      unawaited(changes.cancel());
      unawaited(interfaces.cancel());
      lifecycle.dispose();
      _timer?.cancel();
    });
    scheduleMicrotask(() => unawaited(check()));
    return NetworkState(online: reachability.reachable ?? true, since: DateTime.now());
  }

  Future<void> check() => _check ??= _probe().whenComplete(() => _check = null);

  Future<void> _probe() async {
    state = NetworkState(online: state.online, since: state.since, checking: true, checkedAt: state.checkedAt);
    var reached = false;
    try {
      await ref.read(gatewayProvider).send('GET', '/api/core/ping');
      reached = true;
    } on NetworkException {
      reached = false;
    }
    if (!ref.mounted) return;
    _failures = reached ? 0 : _failures + 1;
    state = NetworkState(online: state.online, since: state.since, checkedAt: DateTime.now());
    _schedule();
  }

  void _onInterfaces(List<ConnectivityResult> results) {
    if (results.every((r) => r == ConnectivityResult.none)) {
      ref.read(reachabilityProvider).report(false);
    } else {
      unawaited(check());
    }
  }

  void _set(bool online) {
    final was = state.online;
    if (online == was) return;
    final now = DateTime.now();
    state = NetworkState(online: online, since: now, checking: state.checking, checkedAt: state.checkedAt);
    _schedule();
    if (online) {
      _resumeUploads();
    } else {
      ref.read(recorderProvider.notifier).wentOffline();
      ref.read(videoUploadsProvider.notifier).wentOffline();
    }
  }

  void _schedule() {
    _timer?.cancel();
    final wait = state.online
        ? _onlineEvery
        : Duration(seconds: min(_offlineMax.inSeconds, pow(2, min(_failures, 5)).toInt()));
    _timer = Timer(wait, () => unawaited(check()));
  }

  void _resumeUploads() {
    ref.read(videoUploadsProvider.notifier).kick();
    ref.read(backlogProvider.notifier).wake();
    ref.read(recorderProvider.notifier).reconnectNow();
  }
}

final networkProvider = NotifierProvider<NetworkMonitor, NetworkState>(NetworkMonitor.new);

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../providers.dart';
import 'mqtt_uploader.dart';
import 'outbox.dart';
import 'upload_queue.dart';

class BacklogState {
  const BacklogState({
    this.pending = 0,
    this.uploading = false,
    this.scope,
    this.link,
    this.error,
    this.blocked = const {},
  });

  /// Readings on disk that this phone holds a key to send, outside the
  /// scope a recording is sending itself.
  final int pending;
  final bool uploading;

  /// The scope being sent right now.
  final Scope? scope;
  final LinkState? link;
  final String? error;

  /// Readings this phone cannot send, by scope: it has no key for them, or
  /// the broker refused the key.
  final Map<Scope, int> blocked;
}

/// Sends readings left in the outbox by earlier recordings, one scope at a
/// time, whenever the app is open, including while it records. A recording
/// sends its own scope's readings, old ones included, so the backlog keeps
/// off that scope: both would connect with the same client id.
class Backlog extends Notifier<BacklogState> {
  /// Ingest reports a rate-limited batch after the broker acks it, so a
  /// drained scope waits this long before its acked rows are deleted.
  static const _linger = Duration(seconds: 3);

  Scope? _excluded;
  Scope? _current;
  Future<void>? _running;
  Future<bool>? _sending;
  MqttUploader? _uploader;
  Completer<bool>? _scopeDone;
  bool _recheck = false;

  @override
  BacklogState build() {
    ref.onDispose(() => unawaited(_uploader?.stop(grace: Duration.zero)));
    scheduleMicrotask(resume);
    return const BacklogState();
  }

  /// Hands [scope] over to a recording, waiting until the backlog has let go
  /// of its connection. Other scopes keep sending.
  Future<void> exclude(Scope scope) async {
    _excluded = scope;
    if (_current == scope) {
      _finishScope(true);
      await _sending?.then((_) {}, onError: (Object _) {});
    }
  }

  /// Takes back the scope a recording finished with.
  void include() {
    _excluded = null;
    resume();
  }

  /// Starts sending, or has a running drain look again at scopes it gave up
  /// on, since a key may have been added or replaced.
  void resume() {
    _recheck = true;
    _running ??= _drain().whenComplete(() => _running = null);
  }

  /// The network is back: reconnect now instead of waiting out the backoff.
  void wake() {
    _uploader?.reconnectNow();
    resume();
  }

  Future<void> _drain() async {
    final outbox = ref.read(outboxProvider);
    final keys = ref.read(keyStoreProvider);
    final blocked = <Scope>{};
    try {
      while (ref.mounted) {
        if (_recheck) {
          _recheck = false;
          blocked.clear();
        }
        final pending = await outbox.pending();
        final sendable = <Scope, String>{};
        for (final scope in pending.keys) {
          if (scope == _excluded || blocked.contains(scope)) continue;
          final key = await keys.read(scope.deviceId, scope.vehicleId);
          if (key == null) {
            blocked.add(scope);
          } else {
            sendable[scope] = key;
          }
        }
        final stuck = {for (final s in blocked) s: ?pending[s]};
        final total = sendable.keys.fold(0, (n, s) => n + pending[s]!);
        if (sendable.isEmpty) {
          state = BacklogState(blocked: stuck);
          return;
        }
        final (scope, apiKey) = (sendable.keys.first, sendable.values.first);
        state = BacklogState(pending: total, uploading: true, scope: scope, link: LinkState.connecting, blocked: stuck);
        final sending = _sending = _send(outbox, scope, apiKey);
        if (!await sending) blocked.add(scope);
      }
    } on Exception catch (e) {
      state = BacklogState(pending: state.pending, blocked: state.blocked, error: 'Could not send saved readings: $e');
    }
  }

  /// Returns false when the broker refuses this scope's key.
  Future<bool> _send(Outbox outbox, Scope scope, String apiKey) async {
    if (scope == _excluded) return true;
    _current = scope;
    final done = Completer<bool>();
    _scopeDone = done;
    try {
      final others = state.pending - await outbox.count(scope);
      final queue = UploadQueue(outbox: outbox, scope: scope);
      await queue.open();
      Timer? linger;
      late final MqttUploader uploader;

      void check() {
        state = BacklogState(
          pending: others + queue.queued,
          uploading: true,
          scope: scope,
          link: uploader.state,
          error: uploader.lastError,
          blocked: state.blocked,
        );
        if (uploader.state == LinkState.refused) _finishScope(false);
        if (!queue.isEmpty) {
          linger?.cancel();
          linger = null;
        } else {
          linger ??= Timer(_linger, () {
            if (queue.isEmpty) _finishScope(true);
          });
        }
      }

      uploader = MqttUploader(
        config: ref.read(configProvider),
        apiKey: apiKey,
        queue: queue,
        reachability: ref.read(reachabilityProvider),
        onChange: check,
        onReport: (_) {},
      );
      final meters = ref.read(uploadMetersProvider);
      queue
        ..onChange = check
        ..onSent = meters.signalsSent
        ..onError = (e) => state = BacklogState(
          pending: state.pending,
          uploading: true,
          scope: scope,
          blocked: state.blocked,
          error: '$e',
        );
      _uploader = uploader;
      if (!done.isCompleted) {
        uploader.start();
        check();
      }
      final result = await done.future;
      linger?.cancel();
      await uploader.stop(grace: Duration.zero);
      await queue.close();
      return result;
    } finally {
      _uploader = null;
      _scopeDone = null;
      _current = null;
    }
  }

  void _finishScope(bool result) {
    final done = _scopeDone;
    if (done != null && !done.isCompleted) done.complete(result);
  }
}

final backlogProvider = NotifierProvider<Backlog, BacklogState>(Backlog.new);

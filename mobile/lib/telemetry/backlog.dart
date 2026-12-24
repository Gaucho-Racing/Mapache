import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../providers.dart';
import 'mqtt_uploader.dart';
import 'outbox.dart';
import 'upload_queue.dart';

class BacklogState {
  const BacklogState({this.pending = 0, this.uploading = false, this.link, this.error});

  /// Readings on disk that this phone holds a key to send.
  final int pending;
  final bool uploading;
  final LinkState? link;
  final String? error;
}

/// Sends readings left in the outbox by earlier recordings, one scope at a
/// time, whenever the phone is not recording. Recording pauses it first,
/// because both would connect with the same client id for that vehicle.
class Backlog extends Notifier<BacklogState> {
  /// Ingest reports a rate-limited batch after the broker acks it, so a
  /// drained scope waits this long before its acked rows are deleted.
  static const _linger = Duration(seconds: 3);

  bool _paused = false;
  Future<void>? _running;
  MqttUploader? _uploader;
  Completer<bool>? _scopeDone;

  @override
  BacklogState build() {
    ref.onDispose(() => unawaited(_uploader?.stop(grace: Duration.zero)));
    scheduleMicrotask(resume);
    return const BacklogState();
  }

  /// Stops sending and waits until the drain has let go of its connection.
  Future<void> pause() async {
    _paused = true;
    _finishScope(true);
    await _running;
  }

  void resume() {
    _paused = false;
    _running ??= _drain().whenComplete(() => _running = null);
  }

  Future<void> _drain() async {
    final outbox = ref.read(outboxProvider);
    final keys = ref.read(keyStoreProvider);
    final unsendable = <Scope>{};
    try {
      while (!_paused) {
        final pending = await outbox.pending();
        final sendable = <Scope, String>{};
        for (final scope in pending.keys.where((s) => !unsendable.contains(s))) {
          final key = await keys.read(scope.deviceId, scope.vehicleId);
          if (key == null) {
            unsendable.add(scope);
          } else {
            sendable[scope] = key;
          }
        }
        final total = sendable.keys.fold(0, (n, s) => n + pending[s]!);
        if (sendable.isEmpty) {
          state = BacklogState(pending: total);
          return;
        }
        final (scope, apiKey) = (sendable.keys.first, sendable.values.first);
        state = BacklogState(pending: total, uploading: true, link: LinkState.connecting);
        if (!await _send(outbox, scope, apiKey)) unsendable.add(scope);
      }
    } on Exception catch (e) {
      state = BacklogState(pending: state.pending, error: 'Could not send saved readings: $e');
    }
  }

  /// Returns false when the broker refuses this scope's key.
  Future<bool> _send(Outbox outbox, Scope scope, String apiKey) async {
    if (_paused) return true;
    final others = state.pending - await outbox.count(scope);
    final queue = UploadQueue(outbox: outbox, scope: scope);
    await queue.open();
    final done = Completer<bool>();
    _scopeDone = done;
    Timer? linger;
    late final MqttUploader uploader;

    void check() {
      state = BacklogState(
        pending: others + queue.queued,
        uploading: true,
        link: uploader.state,
        error: uploader.lastError,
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
      onChange: check,
      onReport: (_) {},
    );
    queue
      ..onChange = check
      ..onError = (e) => state = BacklogState(pending: state.pending, uploading: true, error: '$e');
    _uploader = uploader;
    uploader.start();
    check();
    final result = await done.future;
    linger?.cancel();
    await uploader.stop(grace: Duration.zero);
    await queue.close();
    _uploader = null;
    _scopeDone = null;
    return result;
  }

  void _finishScope(bool result) {
    final done = _scopeDone;
    if (done != null && !done.isCompleted) done.complete(result);
  }
}

final backlogProvider = NotifierProvider<Backlog, BacklogState>(Backlog.new);

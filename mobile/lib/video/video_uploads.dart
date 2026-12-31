import 'dart:async';
import 'dart:io';
import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../data/gateway.dart';
import '../providers.dart';
import '../telemetry/recorder.dart';
import '../telemetry/outbox.dart';
import 'media_client.dart';
import 'video_store.dart';

class VideoUploadsState {
  const VideoUploadsState({
    this.pending = 0,
    this.uploaded = 0,
    this.uploading = false,
    this.error,
    this.refused = false,
    this.revision = 0,
  });

  /// Segments on this phone that have not uploaded yet.
  final int pending;

  /// Segments uploaded since the app started.
  final int uploaded;
  final bool uploading;
  final String? error;

  /// Media refused the upload key, so nothing more goes up until it changes.
  final bool refused;

  /// Bumped whenever a video or segment changes, so lists know to reload.
  final int revision;
}

class _Refused implements Exception {
  _Refused(this.message);

  final String message;
}

/// Uploads every recorded segment as soon as it is written, whether or not
/// the phone is still recording, and retries with backoff when the network
/// or media is unavailable. Nothing that has not uploaded is ever deleted.
class VideoUploads extends Notifier<VideoUploadsState> {
  static const _maxBackoff = Duration(seconds: 30);

  /// Segments of one video upload this many at a time at most.
  static const maxParallel = 3;

  Future<void>? _running;
  bool _again = false;
  bool _sealed = false;
  int _uploaded = 0;
  int _revision = 0;
  Completer<void>? _wake;

  /// How many segments may upload at once right now. It starts at one, grows
  /// by one with each segment that uploads, and drops back to one on any
  /// failure or when the phone goes offline, so a connection that has just
  /// come back is not flooded.
  int _parallel = 1;

  @override
  VideoUploadsState build() {
    scheduleMicrotask(kick);
    return const VideoUploadsState();
  }

  /// Starts a pass over the queue, or asks the running one to go again.
  void kick() {
    _wake?.complete();
    _wake = null;
    if (_running != null) {
      _again = true;
      return;
    }
    _running = _drain().whenComplete(() => _running = null);
  }

  /// The phone went offline: start slow again once it is back.
  void wentOffline() => _parallel = 1;

  /// Something changed in the store outside the uploader, such as a new
  /// segment, so anything listing segments should reload.
  void changed() {
    _revision++;
    unawaited(_publish());
  }

  Future<void> _drain() async {
    final store = ref.read(videoStoreProvider);
    var failures = 0;
    var retry = false;
    await store.prune();
    if (!_sealed) {
      _sealed = true;
      await store.sealInterrupted(except: ref.read(recorderProvider.notifier).videoId);
    }
    do {
      _again = false;
      retry = false;
      final refused = <Scope, String>{};
      await _publish(uploading: true);
      for (final video in await store.videos()) {
        if (video.problem != null || refused.containsKey(video.scope)) continue;
        final apiKey = await ref.read(keyStoreProvider).read(video.scope.deviceId, video.scope.vehicleId);
        if (apiKey == null) continue;
        try {
          await _upload(store, apiKey, video);
          failures = 0;
        } on _Refused catch (e) {
          refused[video.scope] = e.message;
        } on Exception catch (e) {
          retry = true;
          failures++;
          await _publish(error: _describe(e));
          break;
        }
      }
      await _publish(uploading: false, error: refused.values.firstOrNull, refused: refused.isNotEmpty);
      if (retry && !_again) await _sleep(_backoff(failures));
    } while ((_again || retry) && ref.mounted);
  }

  Future<void> _upload(VideoStore store, String apiKey, LocalVideo video) async {
    final media = ref.read(mediaClientProvider);
    try {
      var remoteId = video.remoteId;
      if (remoteId == null) {
        remoteId = await media.createVideo(
          apiKey,
          startedAtUs: video.startedAtUs,
          codec: video.codec,
          width: video.width,
          height: video.height,
        );
        await store.setRemote(video.localId, remoteId);
        await _changed();
      }

      if (!video.initDone && video.initPath != null && video.initSize != null) {
        if (!await File(video.initPath!).exists()) {
          await store.setProblem(video.localId, 'The first segment of this video is missing from the phone.');
          await _changed();
          return;
        }
        await _send(
          request: () => media.requestInit(apiKey, remoteId!, sizeBytes: video.initSize!),
          file: video.initPath!,
          videoId: video.localId,
          size: video.initSize!,
          complete: () => media.completeInit(apiKey, remoteId!),
        );
        await store.initUploaded(video);
        await _changed();
      }

      await _uploadSegments(store, apiKey, video, remoteId);

      final endedAtUs = video.endedAtUs;
      if (endedAtUs != null && !video.finished) {
        await media.finish(apiKey, remoteId, endedAtUs: max(endedAtUs, video.startedAtUs));
        await store.finished(video.localId);
        await _changed();
      }
    } on ApiException catch (e) {
      switch (e.status) {
        case 401 || 403:
          throw _Refused(e.message);
        case 404:
          // Media deletes a video that sat idle with nothing uploaded, so
          // one that has nothing up yet is simply created again.
          if (!video.initDone && !await store.anyUploaded(video.localId)) {
            await store.forgetRemote(video.localId);
            _again = true;
            return;
          }
          await store.setProblem(video.localId, 'Mapache no longer has this video. Its files are kept on the phone.');
          await _changed();
        case 400:
          await store.setProblem(video.localId, e.message);
          await _changed();
        default:
          rethrow;
      }
    }
  }

  /// Uploads the video's unsent segments up to [_parallel] at a time. The
  /// first failure stops new uploads, lets the running ones finish, and is
  /// rethrown.
  Future<void> _uploadSegments(VideoStore store, String apiKey, LocalVideo video, String remoteId) async {
    final running = <Future<void>>{};
    Object? failure;
    StackTrace? failureTrace;
    for (final segment in await store.unsent(video.localId)) {
      while (failure == null && running.length >= _parallel) {
        await Future.any(running);
      }
      if (failure != null || !ref.mounted) break;
      late final Future<void> task;
      task = _uploadSegment(store, apiKey, video, remoteId, segment)
          .then<void>((_) {
            _parallel = min(maxParallel, _parallel + 1);
          })
          .catchError((Object e, StackTrace trace) {
            _parallel = 1;
            failure ??= e;
            failureTrace ??= trace;
          })
          .whenComplete(() => running.remove(task));
      running.add(task);
    }
    await Future.wait(running.toList());
    if (failure case final error?) Error.throwWithStackTrace(error, failureTrace!);
  }

  Future<void> _uploadSegment(
    VideoStore store,
    String apiKey,
    LocalVideo video,
    String remoteId,
    LocalSegment segment,
  ) async {
    final media = ref.read(mediaClientProvider);
    if (!await File(segment.path).exists()) {
      await store.segmentRejected(video.localId, segment, 'The file is missing from the phone.');
      await _changed();
      return;
    }
    try {
      await _send(
        request: () => media.requestSegment(
          apiKey,
          remoteId,
          segment.seq,
          startedAtUs: segment.startedAtUs,
          durationUs: segment.durationUs,
          sizeBytes: segment.sizeBytes,
        ),
        file: segment.path,
        videoId: video.localId,
        seq: segment.seq,
        size: segment.sizeBytes,
        complete: () => media.completeSegment(apiKey, remoteId, segment.seq),
      );
    } on _Refused {
      rethrow;
    } on Exception catch (e) {
      if (e is ApiException && e.status == 400) {
        await store.segmentRejected(video.localId, segment, e.message);
        await _changed();
        return;
      }
      await store.segmentFailed(video.localId, segment, _describe(e));
      await _changed();
      rethrow;
    }
    await store.segmentUploaded(video.localId, segment);
    _uploaded++;
    await _changed();
  }

  /// Presigns, uploads and confirms one file. Media answers 409 when it
  /// already has the file, so a retry after a lost response just confirms.
  Future<void> _send({
    required Future<PresignedUpload> Function() request,
    required String file,
    required String videoId,
    int? seq,
    required int size,
    required Future<void> Function() complete,
  }) async {
    final PresignedUpload upload;
    try {
      upload = await request();
    } on ApiException catch (e) {
      if (e.status != 409) rethrow;
      try {
        await complete();
        return;
      } on ApiException catch (e) {
        if (e.status == 409) throw _Refused(e.message);
        rethrow;
      }
    }
    final meters = ref.read(uploadMetersProvider);
    final key = '$videoId/${seq ?? 'init'}';
    var reported = 0;
    meters.videoFiles[key] = (videoId: videoId, seq: seq, sent: 0, total: size);
    try {
      await ref
          .read(mediaClientProvider)
          .put(
            upload,
            File(file),
            onProgress: (sent) {
              meters.videoBytes.add(sent - reported);
              reported = sent;
              meters.videoFiles[key] = (videoId: videoId, seq: seq, sent: sent, total: size);
            },
          );
    } finally {
      meters.videoFiles.remove(key);
    }
    await complete();
  }

  Duration _backoff(int failures) =>
      Duration(milliseconds: min(_maxBackoff.inMilliseconds, 1000 * pow(2, min(failures, 6)).toInt()));

  Future<void> _sleep(Duration d) async {
    final wake = _wake = Completer<void>();
    await Future.any([wake.future, Future<void>.delayed(d)]);
    if (identical(_wake, wake)) _wake = null;
  }

  String _describe(Exception e) => switch (e) {
    ApiException(:final status) when status == 429 || status >= 500 => 'Mapache is busy; retrying.',
    NetworkException() => 'Offline; uploads resume once the connection is back.',
    StorageRejected(:final status) => 'Storage refused the upload ($status); retrying.',
    _ => e.toString(),
  };

  Future<void> _changed() {
    _revision++;
    return _publish();
  }

  Future<void> _publish({bool? uploading, String? error, bool? refused}) async {
    if (!ref.mounted) return;
    final pending = await ref.read(videoStoreProvider).pendingSegments();
    if (!ref.mounted) return;
    state = VideoUploadsState(
      pending: pending,
      uploaded: _uploaded,
      uploading: uploading ?? state.uploading,
      error: error ?? (uploading == true ? null : state.error),
      refused: refused ?? state.refused,
      revision: _revision,
    );
  }
}

final videoUploadsProvider = NotifierProvider<VideoUploads, VideoUploadsState>(VideoUploads.new);

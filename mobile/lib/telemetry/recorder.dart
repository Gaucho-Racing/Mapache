import 'dart:async';
import 'dart:io';

import 'dart:math';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:path/path.dart' as p;
import 'package:uuid/uuid.dart';
import 'package:wakelock_plus/wakelock_plus.dart';

import '../data/network.dart';
import '../obd/obd_settings.dart';
import '../obd/obd_source.dart';
import '../providers.dart';
import '../video/camera.dart';
import '../video/video_settings.dart';
import '../video/video_store.dart';
import '../video/video_uploads.dart';
import 'backlog.dart';
import 'mqtt_uploader.dart';
import 'outbox.dart';
import 'signal.dart';
import 'upload_queue.dart';

class RecorderState {
  const RecorderState({
    this.recording = false,
    this.starting = false,
    this.vehicleId,
    this.recordingId,
    this.link,
    this.linkError,
    this.latest = const {},
    this.sent = 0,
    this.queued = 0,
    this.dropped = 0,
    this.reports = const [],
    this.error,
    this.needsSettings = false,
    this.video = false,
    this.videoSegments = 0,
    this.videoError,
    this.live,
    this.liveError,
    this.obd,
  });

  final bool recording;
  final bool starting;
  final String? vehicleId;

  /// The local recording this session saves under, which its video shares.
  final String? recordingId;
  final LinkState? link;
  final String? linkError;
  final Map<String, Signal> latest;
  final int sent;
  final int queued;
  final int dropped;
  final List<IngestReport> reports;
  final String? error;
  final bool needsSettings;

  /// Whether this recording includes video, and how many segments it wrote.
  final bool video;
  final int videoSegments;
  final String? videoError;

  /// Where streaming to the web stands, or null when it is off.
  final LiveState? live;
  final String? liveError;

  /// Where reading the car stands, or null when this recording does not.
  final ObdStatus? obd;
}

class CannotRecord implements Exception {
  CannotRecord(this.message, {this.needsSettings = false});

  final String message;
  final bool needsSettings;
}

/// Streams the phone's signals to one vehicle while recording. Every source
/// produces named signals, so adding a sensor means adding a source.
class Recorder extends Notifier<RecorderState> {
  static const _maxReports = 50;
  static const _healthEvery = Duration(seconds: 10);
  static const _weatherEvery = Duration(minutes: 10);
  static const _weatherRetry = Duration(minutes: 1);

  UploadQueue? _queue;
  MqttUploader? _uploader;
  String? _recordingId;
  StreamSubscription<Position>? _gps;
  Timer? _health;
  ObdSource? _obd;

  /// When to next ask for the weather, or null to ask at the next GPS fix.
  DateTime? _weatherDue;
  bool _weatherInFlight = false;
  Map<String, Signal> _latest = const {};
  List<IngestReport> _reports = const [];
  StreamSubscription<CameraEvent>? _cameraEvents;
  Future<void> _videoOps = Future.value();
  String? _videoRecordingId;

  /// The video being written now; a recording starts a new one each time
  /// the camera comes back from a pause.
  String? _videoId;

  /// The local video the camera is writing to, if any.
  String? get videoId => _videoId;
  String? _videoDir;
  int _videoPart = 1;
  bool _videoStarted = false;
  int _videoSegments = 0;
  String? _videoError;
  LiveState? _live;
  String? _liveError;

  /// The upload key while this recording wants live video, so the stream can
  /// be started again after it drops.
  String? _liveKey;
  Timer? _liveRetry;
  int _liveFailures = 0;

  @override
  RecorderState build() {
    ref.onDispose(() {
      unawaited(_uploader?.stop(grace: Duration.zero));
      unawaited(_teardown());
    });
    return const RecorderState();
  }

  Future<void> start({required String orgId, required String deviceId, required String vehicleId}) async {
    if (state.recording || state.starting) return;
    state = RecorderState(starting: true, vehicleId: vehicleId);
    final scope = (deviceId: deviceId, vehicleId: vehicleId);
    _recordingId = null;
    final outbox = ref.read(outboxProvider);
    final backlog = ref.read(backlogProvider.notifier);
    try {
      final apiKey = await ref.read(keyStoreProvider).read(deviceId, vehicleId);
      if (apiKey == null) {
        throw CannotRecord('This phone has no upload key for that vehicle. Replace its key below.');
      }
      await _ensureLocation();
      final video = await _videoSettings();
      if (video != null) await _ensureCamera(microphone: video.audio);

      final recordingId = const Uuid().v4();
      await outbox.startRecording(recordingId, scope, video: video != null);
      _recordingId = recordingId;
      if (video != null) {
        await _startVideo(scope, video, recordingId);
        if (video.live) {
          _liveKey = apiKey;
          _liveFailures = 0;
          unawaited(_startLive());
        }
      }

      await backlog.exclude(scope);
      final queue = UploadQueue(outbox: outbox, scope: scope, recordingId: recordingId)
        ..onChange = _publish
        ..onSent = ref.read(uploadMetersProvider).signalsSent
        ..onError = (e) => state = _snapshot(error: 'Could not save readings: $e');
      await queue.open();
      final uploader = MqttUploader(
        config: ref.read(configProvider),
        apiKey: apiKey,
        queue: queue,
        reachability: ref.read(reachabilityProvider),
        onChange: _publish,
        onReport: (report) {
          _reports = [report, ..._reports].take(_maxReports).toList();
          _publish();
        },
      );
      _queue = queue;
      _uploader = uploader;
      _latest = const {};
      _reports = const [];
      _weatherDue = null;
      _gps = Geolocator.getPositionStream(locationSettings: _locationSettings()).listen(
        (position) {
          _record(queue, GpsSignals.fromPosition(position));
          _maybeFetchWeather(queue, position);
        },
        onError: (Object e) {
          state = _snapshot(error: 'Location stopped: $e');
        },
      );
      _health = Timer.periodic(_healthEvery, (_) => unawaited(_sampleHealth(queue)));
      unawaited(_sampleHealth(queue));
      if (await ref.read(obdEnabledProvider.future)) _startObd(queue, orgId, vehicleId);
      await WakelockPlus.enable();
      uploader.start();
      state = _snapshot(recording: true);
    } on CannotRecord catch (e) {
      await _abandon();
      state = RecorderState(error: e.message, needsSettings: e.needsSettings);
    } on Exception catch (e) {
      await _abandon();
      state = RecorderState(error: 'Could not start recording: $e');
    }
    if (!state.recording) backlog.include();
  }

  /// The network is back: skip the reconnect backoff and restart live video
  /// if it is waiting or gave up.
  void reconnectNow() {
    _uploader?.reconnectNow();
    if (_live == LiveState.waiting || _live == LiveState.failed) {
      _liveFailures = 0;
      unawaited(_startLive());
    }
  }

  /// The network is gone: stop retrying live video until it is back.
  void wentOffline() {
    _liveRetry?.cancel();
    if (_live == LiveState.failed) {
      _live = LiveState.waiting;
      _liveError = null;
      _publish();
    }
  }

  Future<void> _abandon() async {
    await _teardown();
    final id = _recordingId;
    _recordingId = null;
    if (id != null) await ref.read(outboxProvider).discardRecording(id);
  }

  Future<void> stop() async {
    if (!state.recording) return;
    await _gps?.cancel();
    _gps = null;
    _health?.cancel();
    _health = null;
    await _stopObd();
    await _stopVideo();
    await _uploader?.stop();
    await _queue?.close();
    final last = _snapshot(recording: false);
    await _teardown();
    final id = _recordingId;
    _recordingId = null;
    if (id != null) await ref.read(outboxProvider).endRecording(id);
    state = last;
    ref.read(backlogProvider.notifier).include();
  }

  Future<void> _teardown() async {
    await _gps?.cancel();
    _gps = null;
    _health?.cancel();
    _health = null;
    await _stopObd();
    await _stopVideo();
    _uploader = null;
    _queue = null;
    await WakelockPlus.disable();
  }

  /// Queues readings for upload, unless the recording they belong to ended.
  void _record(UploadQueue queue, List<Signal> signals) {
    if (signals.isEmpty || !identical(_queue, queue)) return;
    unawaited(queue.add(signals));
    _latest = {..._latest, for (final s in signals) s.name: s};
    _publish();
  }

  void _startObd(UploadQueue queue, String orgId, String vehicleId) {
    final api = ref.read(apiProvider);
    _obd = ObdSource(
      url: ref.read(configProvider).obdUri,
      loadPlan: () => api.obdPlan(orgId, vehicleId),
      onReadings: (frames, decoded) {
        if (!identical(_queue, queue)) return;
        unawaited(queue.add(frames));
        _latest = {..._latest, for (final s in decoded) s.name: s};
        _publish();
      },
      onStatus: _publish,
    )..start();
  }

  Future<void> _stopObd() async {
    final obd = _obd;
    await obd?.close();
    if (identical(_obd, obd)) _obd = null;
  }

  Future<void> _sampleHealth(UploadQueue queue) async {
    _record(queue, await ref.read(phoneHealthProvider).sample());
  }

  /// Weather is best effort: a failed lookup only waits a minute to retry.
  void _maybeFetchWeather(UploadQueue queue, Position position) {
    final due = _weatherDue;
    if (_weatherInFlight || (due != null && DateTime.now().isBefore(due))) return;
    _weatherInFlight = true;
    unawaited(() async {
      try {
        _record(queue, await ref.read(weatherProvider).current(position.latitude, position.longitude));
        _weatherDue = DateTime.now().add(_weatherEvery);
      } on Exception {
        _weatherDue = DateTime.now().add(_weatherRetry);
      } finally {
        _weatherInFlight = false;
      }
    }());
  }

  void _publish() {
    if (_queue == null) return;
    state = _snapshot();
  }

  RecorderState _snapshot({bool? recording, String? error}) {
    final queue = _queue;
    final uploader = _uploader;
    return RecorderState(
      recording: recording ?? state.recording,
      vehicleId: state.vehicleId,
      recordingId: _recordingId,
      link: uploader?.state,
      linkError: uploader?.lastError,
      latest: _latest,
      sent: queue?.sent ?? state.sent,
      queued: queue?.queued ?? state.queued,
      dropped: queue?.dropped ?? state.dropped,
      reports: _reports,
      error: error ?? state.error,
      video: state.video,
      videoSegments: _videoSegments,
      videoError: _videoError,
      live: _live,
      liveError: _liveError,
      obd: _obd?.status,
    );
  }

  Future<VideoSettings?> _videoSettings() async {
    if (!VideoCamera.supported) return null;
    final settings = await ref.read(videoSettingsProvider.future);
    return settings.enabled ? settings : null;
  }

  Future<void> _ensureCamera({required bool microphone}) async {
    final camera = ref.read(cameraProvider);
    final caps = await camera.capabilities();
    await _ensureAccess(caps.access, () => camera.requestAccess(), 'Camera', 'turn video off');
    if (microphone) {
      await _ensureAccess(
        caps.microphone,
        () => camera.requestAccess(microphone: true),
        'Microphone',
        'turn audio off',
      );
    }
  }

  Future<void> _ensureAccess(CameraAccess access, Future<bool> Function() request, String what, String instead) async {
    if (access == CameraAccess.notDetermined) {
      access = await request() ? CameraAccess.authorized : CameraAccess.denied;
    }
    switch (access) {
      case CameraAccess.authorized:
        return;
      case CameraAccess.restricted:
        throw CannotRecord('$what access is restricted on this phone. Change it or $instead to record.');
      case CameraAccess.denied || CameraAccess.notDetermined:
        throw CannotRecord(
          '$what access is off for Mapache. Allow it in Settings or $instead to record.',
          needsSettings: true,
        );
    }
  }

  /// Starts the camera writing segments into a new video's directory. Events
  /// are saved one at a time, in order, so the video row exists before its
  /// init and segments arrive.
  Future<void> _startVideo(Scope scope, VideoSettings settings, String recordingId) async {
    final camera = ref.read(cameraProvider);
    final store = ref.read(videoStoreProvider);
    _videoRecordingId = recordingId;
    _videoId = recordingId;
    _videoDir = p.join(store.root.path, recordingId);
    _videoPart = 1;
    _videoStarted = false;
    _videoOps = Future.value();
    _videoSegments = 0;
    _videoError = null;
    _cameraEvents = camera.events.listen((event) {
      _videoOps = _videoOps.then((_) => _onCameraEvent(store, scope, event)).catchError((Object e) {
        _videoError = 'Could not save video: $e';
        _publish();
      });
    });
    try {
      await camera.configure(
        camera: settings.camera,
        width: settings.width,
        height: settings.height,
        fps: settings.fps,
        audio: settings.audio,
        stabilize: settings.stabilize,
      );
      await camera.start(_videoDir!);
    } on PlatformException catch (e) {
      await _cameraEvents?.cancel();
      _cameraEvents = null;
      _videoId = null;
      throw CannotRecord('Could not start video: ${e.message ?? e.code}');
    }
    state = RecorderState(starting: true, vehicleId: state.vehicleId, recordingId: recordingId, video: true);
  }

  Future<void> _onCameraEvent(VideoStore store, Scope scope, CameraEvent event) async {
    final videoId = _videoId;
    if (videoId == null) return;
    switch (event) {
      case CameraStarted():
        _videoStarted = true;
        await store.addVideo(
          localId: videoId,
          recordingId: _videoRecordingId!,
          scope: scope,
          dir: _videoDir!,
          codec: event.codec,
          width: event.width,
          height: event.height,
          startedAtUs: event.startedAtUs,
        );
        ref.read(videoUploadsProvider.notifier).changed();
      case InitWritten():
        await store.setInit(videoId, path: event.path, sizeBytes: event.sizeBytes);
        ref.read(videoUploadsProvider.notifier).kick();
      case SegmentWritten():
        await store.addSegment(
          videoId,
          LocalSegment(
            seq: event.seq,
            path: event.path,
            sizeBytes: event.sizeBytes,
            startedAtUs: event.startedAtUs,
            durationUs: event.durationUs,
          ),
        );
        _videoSegments++;
        _publish();
        ref.read(videoUploadsProvider.notifier)
          ..changed()
          ..kick();
      case LiveChanged(state: LiveState.failed):
        _liveFailed(event.message ?? 'disconnected');
      case LiveChanged():
        if (event.state == LiveState.live) _liveFailures = 0;
        _live = event.state;
        _liveError = null;
        _publish();
      case CameraPaused():
        await _nextVideo(store, videoId, event.endedAtUs);
      case CameraFailed():
        _videoError = event.message;
        _publish();
    }
  }

  /// Seals the paused video and points the camera at the next one. A pause
  /// before any frame was written keeps the same, still empty, video.
  Future<void> _nextVideo(VideoStore store, String videoId, int? endedAtUs) async {
    if (_videoStarted) {
      await _endVideo(store, videoId, endedAtUs);
      _videoPart++;
      _videoId = '${_videoRecordingId}_$_videoPart';
      _videoDir = p.join(store.root.path, _videoId);
      _videoStarted = false;
    }
    if (_cameraEvents == null) return;
    try {
      await ref.read(cameraProvider).resume(_videoDir!);
    } on PlatformException catch (e) {
      _videoError = 'Video could not resume: ${e.message ?? e.code}';
      _publish();
    }
  }

  Future<void> _endVideo(VideoStore store, String videoId, int? endedAtUs) async {
    await store.end(videoId, endedAtUs ?? await store.lastSegmentEnd(videoId) ?? DateTime.now().microsecondsSinceEpoch);
    ref.read(videoUploadsProvider.notifier)
      ..changed()
      ..kick();
  }

  /// Streaming to the web is best effort: the recording never depends on it.
  /// Offline it waits for the connection; when it fails online it tries
  /// again with backoff, and as soon as the network comes back.
  Future<void> _startLive() async {
    final apiKey = _liveKey;
    if (apiKey == null || _cameraEvents == null) return;
    _liveRetry?.cancel();
    if (!ref.read(networkProvider).online) {
      _live = LiveState.waiting;
      _liveError = null;
      _publish();
      return;
    }
    _live = LiveState.connecting;
    _liveError = null;
    _publish();
    try {
      final token = await ref.read(mediaClientProvider).publishLive(apiKey);
      if (_cameraEvents == null || _liveKey == null) return;
      await ref.read(cameraProvider).startLive(url: token.url, token: token.token);
    } on Exception catch (e) {
      _liveFailed('$e');
    }
  }

  void _liveFailed(String message) {
    if (_cameraEvents == null || _liveKey == null) return;
    _liveRetry?.cancel();
    if (!ref.read(networkProvider).online) {
      _live = LiveState.waiting;
      _liveError = null;
    } else {
      final wait = Duration(seconds: min(30, 5 * pow(2, min(_liveFailures, 3)).toInt()));
      _liveFailures++;
      _live = LiveState.failed;
      _liveError = 'Live video stopped: $message. Retrying in ${wait.inSeconds}s.';
      _liveRetry = Timer(wait, () => unawaited(_startLive()));
    }
    _publish();
  }

  Future<void> _stopVideo() async {
    final events = _cameraEvents;
    if (events == null) return;
    _cameraEvents = null;
    _liveKey = null;
    _liveRetry?.cancel();
    _live = null;
    _liveError = null;
    int? endedAtUs;
    try {
      endedAtUs = await ref.read(cameraProvider).stop();
    } on PlatformException catch (e) {
      _videoError = 'Video did not stop cleanly: ${e.message ?? e.code}';
    }
    await events.cancel();
    await _videoOps;
    final videoId = _videoId;
    _videoId = null;
    _videoDir = null;
    _videoRecordingId = null;
    if (videoId != null && _videoStarted) {
      await _endVideo(ref.read(videoStoreProvider), videoId, endedAtUs);
    }
    _videoStarted = false;
    ref.read(videoUploadsProvider.notifier).kick();
  }

  Future<void> _ensureLocation() async {
    if (!await Geolocator.isLocationServiceEnabled()) {
      throw CannotRecord('Location services are off. Turn them on to record.', needsSettings: true);
    }
    var permission = await Geolocator.checkPermission();
    if (permission == LocationPermission.denied) permission = await Geolocator.requestPermission();
    switch (permission) {
      case LocationPermission.whileInUse || LocationPermission.always:
        return;
      case LocationPermission.deniedForever:
        throw CannotRecord('Location access is off for Mapache. Allow it in Settings to record.', needsSettings: true);
      case LocationPermission.denied || LocationPermission.unableToDetermine:
        throw CannotRecord('Mapache needs your location to record GPS.');
    }
  }

  LocationSettings _locationSettings() {
    if (Platform.isAndroid) {
      return AndroidSettings(
        accuracy: LocationAccuracy.best,
        distanceFilter: 0,
        intervalDuration: const Duration(seconds: 1),
        foregroundNotificationConfig: const ForegroundNotificationConfig(
          notificationTitle: 'Recording',
          notificationText: 'Mapache is recording GPS and uploading telemetry.',
          notificationChannelName: 'Recording',
          setOngoing: true,
        ),
      );
    }
    if (Platform.isIOS) {
      return AppleSettings(
        accuracy: LocationAccuracy.bestForNavigation,
        activityType: ActivityType.automotiveNavigation,
        distanceFilter: 0,
        pauseLocationUpdatesAutomatically: false,
        allowBackgroundLocationUpdates: true,
        showBackgroundLocationIndicator: true,
      );
    }
    return const LocationSettings(accuracy: LocationAccuracy.best, distanceFilter: 0);
  }
}

final recorderProvider = NotifierProvider<Recorder, RecorderState>(Recorder.new);

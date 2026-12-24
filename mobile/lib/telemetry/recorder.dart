import 'dart:async';
import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:wakelock_plus/wakelock_plus.dart';

import '../providers.dart';
import 'backlog.dart';
import 'mqtt_uploader.dart';
import 'signal.dart';
import 'upload_queue.dart';

class RecorderState {
  const RecorderState({
    this.recording = false,
    this.starting = false,
    this.vehicleId,
    this.link,
    this.linkError,
    this.latest = const {},
    this.sent = 0,
    this.queued = 0,
    this.dropped = 0,
    this.reports = const [],
    this.error,
    this.needsSettings = false,
  });

  final bool recording;
  final bool starting;
  final String? vehicleId;
  final LinkState? link;
  final String? linkError;
  final Map<String, Signal> latest;
  final int sent;
  final int queued;
  final int dropped;
  final List<IngestReport> reports;
  final String? error;
  final bool needsSettings;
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

  UploadQueue? _queue;
  MqttUploader? _uploader;
  StreamSubscription<Position>? _gps;
  Map<String, Signal> _latest = const {};
  List<IngestReport> _reports = const [];

  @override
  RecorderState build() {
    ref.onDispose(() {
      unawaited(_uploader?.stop(grace: Duration.zero));
      unawaited(_teardown());
    });
    return const RecorderState();
  }

  Future<void> start({required String deviceId, required String vehicleId}) async {
    if (state.recording || state.starting) return;
    state = RecorderState(starting: true, vehicleId: vehicleId);
    try {
      final apiKey = await ref.read(keyStoreProvider).read(deviceId, vehicleId);
      if (apiKey == null) {
        throw CannotRecord('This phone has no upload key for that vehicle. Replace its key below.');
      }
      await _ensureLocation();

      await ref.read(backlogProvider.notifier).pause();
      final queue = UploadQueue(outbox: ref.read(outboxProvider), scope: (deviceId: deviceId, vehicleId: vehicleId))
        ..onChange = _publish
        ..onError = (e) => state = _snapshot(error: 'Could not save readings: $e');
      await queue.open();
      final uploader = MqttUploader(
        config: ref.read(configProvider),
        apiKey: apiKey,
        queue: queue,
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
      _gps = Geolocator.getPositionStream(locationSettings: _locationSettings()).listen(
        (position) {
          final signals = GpsSignals.fromPosition(position);
          unawaited(queue.add(signals));
          _latest = {..._latest, for (final s in signals) s.name: s};
          _publish();
        },
        onError: (Object e) {
          state = _snapshot(error: 'Location stopped: $e');
        },
      );
      await WakelockPlus.enable();
      uploader.start();
      state = _snapshot(recording: true);
    } on CannotRecord catch (e) {
      state = RecorderState(error: e.message, needsSettings: e.needsSettings);
    } on Exception catch (e) {
      await _teardown();
      state = RecorderState(error: 'Could not start recording: $e');
    }
    if (!state.recording) ref.read(backlogProvider.notifier).resume();
  }

  Future<void> stop() async {
    if (!state.recording) return;
    await _gps?.cancel();
    _gps = null;
    await _uploader?.stop();
    await _queue?.close();
    final last = _snapshot(recording: false);
    await _teardown();
    state = last;
    ref.read(backlogProvider.notifier).resume();
  }

  Future<void> _teardown() async {
    await _gps?.cancel();
    _gps = null;
    _uploader = null;
    _queue = null;
    await WakelockPlus.disable();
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
      link: uploader?.state,
      linkError: uploader?.lastError,
      latest: _latest,
      sent: queue?.sent ?? state.sent,
      queued: queue?.queued ?? state.queued,
      dropped: queue?.dropped ?? state.dropped,
      reports: _reports,
      error: error ?? state.error,
    );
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
      );
    }
    if (Platform.isIOS) {
      return AppleSettings(
        accuracy: LocationAccuracy.bestForNavigation,
        activityType: ActivityType.automotiveNavigation,
        distanceFilter: 0,
        pauseLocationUpdatesAutomatically: false,
      );
    }
    return const LocationSettings(accuracy: LocationAccuracy.best, distanceFilter: 0);
  }
}

final recorderProvider = NotifierProvider<Recorder, RecorderState>(Recorder.new);

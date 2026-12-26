import 'dart:io';

import 'package:flutter/services.dart';

enum CameraAccess { authorized, notDetermined, denied, restricted }

class CameraFormat {
  const CameraFormat({required this.camera, required this.width, required this.height, required this.frameRates});

  factory CameraFormat.fromMap(Map<Object?, Object?> m) => CameraFormat(
    camera: m['camera']! as String,
    width: m['width']! as int,
    height: m['height']! as int,
    frameRates: (m['fps']! as List).cast<int>(),
  );

  /// Which back camera records it: `ultraWide`, `wide` or `telephoto`.
  final String camera;
  final int width;
  final int height;
  final List<int> frameRates;

  String get label => '$width×$height';

  String get aspect {
    const known = {'16:9': 16 / 9, '4:3': 4 / 3, '17:9': 17 / 9, '3:2': 3 / 2, '1:1': 1.0, '2:1': 2.0};
    final ratio = width / height;
    for (final MapEntry(:key, :value) in known.entries) {
      if ((ratio - value).abs() < 0.02) return key;
    }
    return '${ratio.toStringAsFixed(2)}:1';
  }
}

/// How the camera app names each back camera.
String lensLabel(String camera) => switch (camera) {
  'ultraWide' => '0.5× ultra wide',
  'wide' => '1× wide',
  'telephoto' => 'Telephoto',
  _ => camera,
};

/// The back cameras the formats come from, widest first.
List<String> lensesOf(List<CameraFormat> formats) {
  const order = ['ultraWide', 'wide', 'telephoto'];
  return {for (final f in formats) f.camera}.toList()..sort((a, b) => order.indexOf(a).compareTo(order.indexOf(b)));
}

class CameraCapabilities {
  const CameraCapabilities({
    required this.access,
    required this.microphone,
    required this.codec,
    required this.formats,
  });

  factory CameraCapabilities.fromMap(Map<Object?, Object?> m) => CameraCapabilities(
    access: CameraAccess.values.byName(m['access']! as String),
    microphone: CameraAccess.values.byName(m['microphone']! as String),
    codec: m['codec']! as String,
    formats: [for (final f in m['formats']! as List) CameraFormat.fromMap(f as Map<Object?, Object?>)],
  );

  final CameraAccess access;
  final CameraAccess microphone;
  final String codec;
  final List<CameraFormat> formats;
}

sealed class CameraEvent {
  const CameraEvent();

  static CameraEvent fromMap(Map<Object?, Object?> m) => switch (m['type']) {
    'started' => CameraStarted(
      codec: m['codec']! as String,
      width: m['width']! as int,
      height: m['height']! as int,
      startedAtUs: m['started_at_us']! as int,
    ),
    'init' => InitWritten(path: m['path']! as String, sizeBytes: m['size_bytes']! as int),
    'segment' => SegmentWritten(
      seq: m['seq']! as int,
      path: m['path']! as String,
      sizeBytes: m['size_bytes']! as int,
      startedAtUs: m['started_at_us']! as int,
      durationUs: m['duration_us']! as int,
    ),
    'paused' => CameraPaused(endedAtUs: m['ended_at_us'] as int?),
    'live' => LiveChanged(LiveState.values.byName(m['state']! as String), message: m['message'] as String?),
    _ => CameraFailed(m['message'] as String? ?? 'The camera stopped.'),
  };
}

class CameraStarted extends CameraEvent {
  const CameraStarted({required this.codec, required this.width, required this.height, required this.startedAtUs});

  final String codec;
  final int width;
  final int height;
  final int startedAtUs;
}

class InitWritten extends CameraEvent {
  const InitWritten({required this.path, required this.sizeBytes});

  final String path;
  final int sizeBytes;
}

class SegmentWritten extends CameraEvent {
  const SegmentWritten({
    required this.seq,
    required this.path,
    required this.sizeBytes,
    required this.startedAtUs,
    required this.durationUs,
  });

  final int seq;
  final String path;
  final int sizeBytes;
  final int startedAtUs;
  final int durationUs;
}

/// The camera was taken away, usually because the app went to the
/// background. The video so far is sealed; recording carries on into a new
/// video once [VideoCamera.resume] names its directory.
class CameraPaused extends CameraEvent {
  const CameraPaused({this.endedAtUs});

  /// The end of the last frame written, when the writer finished cleanly.
  final int? endedAtUs;
}

/// [waiting] is never sent by the camera: the recorder uses it while the
/// phone is offline and the stream will start once it is back.
enum LiveState { connecting, live, reconnecting, failed, waiting }

class LiveChanged extends CameraEvent {
  const LiveChanged(this.state, {this.message});

  final LiveState state;
  final String? message;
}

class CameraFailed extends CameraEvent {
  const CameraFailed(this.message);

  final String message;
}

/// The back camera, recorded natively into fragmented MP4 segments. Only iOS
/// implements it so far.
class VideoCamera {
  static const previewViewType = 'mapache/camera-preview';
  static const _methods = MethodChannel('mapache/video');
  static const _events = EventChannel('mapache/video/events');

  static bool get supported => Platform.isIOS;

  final Stream<CameraEvent> events = _events.receiveBroadcastStream().map(
    (e) => CameraEvent.fromMap(e as Map<Object?, Object?>),
  );

  Future<CameraCapabilities> capabilities() async =>
      CameraCapabilities.fromMap((await _methods.invokeMapMethod<Object?, Object?>('capabilities'))!);

  Future<bool> requestAccess({bool microphone = false}) async =>
      await _methods.invokeMethod<bool>('requestAccess', {'media': microphone ? 'audio' : 'video'}) ?? false;

  Future<void> configure({
    required String camera,
    required int width,
    required int height,
    required int fps,
    required bool audio,
    required bool stabilize,
  }) => _methods.invokeMethod<void>('configure', {
    'camera': camera,
    'width': width,
    'height': height,
    'fps': fps,
    'audio': audio,
    'stabilize': stabilize,
  });

  Future<void> release() => _methods.invokeMethod<void>('release');

  Future<void> start(String dir) => _methods.invokeMethod<void>('start', {'dir': dir});

  /// Carries on after [CameraPaused], writing a new video into [dir].
  Future<void> resume(String dir) => _methods.invokeMethod<void>('resume', {'dir': dir});

  /// Streams what is being recorded to a LiveKit room until [stopLive] or
  /// [stop]. Progress arrives as [LiveChanged] events.
  Future<void> startLive({required String url, required String token}) =>
      _methods.invokeMethod<void>('startLive', {'url': url, 'token': token});

  Future<void> stopLive() => _methods.invokeMethod<void>('stopLive');

  /// The end of the last recorded frame in Unix microseconds, or null when
  /// no frame was recorded.
  Future<int?> stop() => _methods.invokeMethod<int>('stop');
}

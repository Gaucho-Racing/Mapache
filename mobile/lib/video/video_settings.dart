import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../providers.dart';
import 'camera.dart';

class VideoSettings {
  const VideoSettings({
    this.enabled = false,
    this.audio = false,
    this.camera = 'wide',
    this.stabilize = true,
    this.live = false,
    this.width = 1920,
    this.height = 1080,
    this.fps = 30,
  });

  factory VideoSettings.fromJson(Map<String, dynamic> json) => VideoSettings(
    enabled: json['enabled'] as bool? ?? false,
    audio: json['audio'] as bool? ?? false,
    camera: json['camera'] as String? ?? 'wide',
    stabilize: json['stabilize'] as bool? ?? true,
    live: json['live'] as bool? ?? false,
    width: json['width'] as int? ?? 1920,
    height: json['height'] as int? ?? 1080,
    fps: json['fps'] as int? ?? 30,
  );

  final bool enabled;
  final bool audio;

  /// Which back camera records: `ultraWide`, `wide` or `telephoto`.
  final String camera;

  final bool stabilize;

  /// Stream to the web while recording, alongside the full-quality recording.
  final bool live;

  final int width;
  final int height;
  final int fps;

  @override
  bool operator ==(Object other) =>
      other is VideoSettings &&
      other.enabled == enabled &&
      other.audio == audio &&
      other.camera == camera &&
      other.stabilize == stabilize &&
      other.live == live &&
      other.width == width &&
      other.height == height &&
      other.fps == fps;

  @override
  int get hashCode => Object.hash(enabled, audio, camera, stabilize, live, width, height, fps);

  Map<String, dynamic> toJson() => {
    'enabled': enabled,
    'audio': audio,
    'camera': camera,
    'stabilize': stabilize,
    'live': live,
    'width': width,
    'height': height,
    'fps': fps,
  };

  VideoSettings copyWith({
    bool? enabled,
    bool? audio,
    String? camera,
    bool? stabilize,
    bool? live,
    int? width,
    int? height,
    int? fps,
  }) => VideoSettings(
    enabled: enabled ?? this.enabled,
    audio: audio ?? this.audio,
    camera: camera ?? this.camera,
    stabilize: stabilize ?? this.stabilize,
    live: live ?? this.live,
    width: width ?? this.width,
    height: height ?? this.height,
    fps: fps ?? this.fps,
  );

  /// The saved choice if the camera still offers it; otherwise the closest
  /// format it has, keeping the lens if possible and preferring 1080p at 30 fps.
  VideoSettings fitTo(List<CameraFormat> formats) {
    if (formats.isEmpty) return this;
    final lenses = lensesOf(formats);
    final lens = lenses.contains(camera) ? camera : (lenses.contains('wide') ? 'wide' : lenses.first);
    final onLens = formats.where((f) => f.camera == lens);
    final format =
        onLens.where((f) => f.width == width && f.height == height).firstOrNull ??
        onLens.where((f) => f.width == 1920 && f.height == 1080).firstOrNull ??
        onLens.first;
    return copyWith(camera: lens, width: format.width, height: format.height, fps: fitFps(format, fps));
  }

  static int fitFps(CameraFormat format, int wanted) {
    if (format.frameRates.contains(wanted)) return wanted;
    final below = format.frameRates.where((r) => r <= wanted);
    return below.isEmpty ? format.frameRates.first : below.last;
  }
}

class VideoSettingsNotifier extends AsyncNotifier<VideoSettings> {
  static const storageKey = 'mapache.video';

  @override
  Future<VideoSettings> build() async {
    final saved = await ref.read(storeProvider).read(storageKey);
    if (saved == null) return const VideoSettings();
    try {
      return VideoSettings.fromJson(jsonDecode(saved) as Map<String, dynamic>);
    } on FormatException {
      return const VideoSettings();
    }
  }

  Future<void> save(VideoSettings settings) async {
    state = AsyncData(settings);
    await ref.read(storeProvider).write(storageKey, jsonEncode(settings.toJson()));
  }
}

final videoSettingsProvider = AsyncNotifierProvider<VideoSettingsNotifier, VideoSettings>(VideoSettingsNotifier.new);

final cameraCapabilitiesProvider = FutureProvider<CameraCapabilities>(
  (ref) => ref.watch(cameraProvider).capabilities(),
);

/// The saved settings fitted to what this camera offers, or null while video
/// is off or the camera cannot be used, which is when there is no preview.
final previewSettingsProvider = Provider<VideoSettings?>((ref) {
  if (!VideoCamera.supported) return null;
  final settings = ref.watch(videoSettingsProvider).value;
  if (settings == null || !settings.enabled) return null;
  final caps = ref.watch(cameraCapabilitiesProvider).value;
  if (caps == null || caps.access != CameraAccess.authorized || caps.formats.isEmpty) return null;
  return settings.fitTo(caps.formats);
});

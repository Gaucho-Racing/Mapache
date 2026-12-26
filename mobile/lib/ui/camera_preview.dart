import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../providers.dart';
import '../telemetry/recorder.dart';
import '../video/camera.dart';
import '../video/video_settings.dart';
import 'theme.dart';

/// The back camera's live picture. It owns the preview: it sets the camera to
/// [settings] and lets go of it when it leaves the screen. Give it a
/// GlobalKey that outlives layout changes, so rotating the phone moves the
/// native view rather than tearing it down and attaching a second one to the
/// running camera. It also stays alive while scrolled out of view: tearing
/// it down stops the camera, and attaching a new preview layer waits on the
/// capture session on the main thread, which froze scrolling.
class CameraPreview extends ConsumerStatefulWidget {
  const CameraPreview({super.key, required this.settings});

  final VideoSettings settings;

  @override
  ConsumerState<CameraPreview> createState() => _CameraPreviewState();
}

class _CameraPreviewState extends ConsumerState<CameraPreview> with AutomaticKeepAliveClientMixin {
  late final VideoCamera _camera;
  VideoSettings? _configured;
  bool _locked = false;
  String? _error;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _camera = ref.read(cameraProvider);
  }

  @override
  void dispose() {
    if (!_locked) _camera.release();
    super.dispose();
  }

  Future<void> _configure(VideoSettings settings) async {
    if (_configured == settings) return;
    _configured = settings;
    try {
      // The preview never holds the microphone; recording attaches it.
      await _camera.configure(
        camera: settings.camera,
        width: settings.width,
        height: settings.height,
        fps: settings.fps,
        audio: false,
        stabilize: settings.stabilize,
      );
      if (mounted && _error != null) setState(() => _error = null);
    } on PlatformException catch (e) {
      if (mounted) setState(() => _error = e.message ?? e.code);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final recorder = ref.watch(recorderProvider);
    _locked = recorder.recording || recorder.starting;
    if (!_locked) {
      final settings = widget.settings.copyWith(audio: false);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _configure(settings);
      });
    }
    return ColoredBox(
      color: Colors.black,
      child: Stack(
        fit: StackFit.expand,
        children: [
          const UiKitView(viewType: VideoCamera.previewViewType),
          if (_error != null)
            Center(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  _error!,
                  textAlign: TextAlign.center,
                  style: const TextStyle(fontSize: 13, color: Palette.critical),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

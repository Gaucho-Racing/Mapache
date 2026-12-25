import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:material_ui/material_ui.dart';

import '../providers.dart';
import '../telemetry/recorder.dart';
import '../video/camera.dart';
import '../video/video_settings.dart';
import '../video/video_uploads.dart';
import 'kit.dart';
import 'nav.dart';
import 'segments_screen.dart';
import 'theme.dart';

/// Turns video on for the next recording and picks its format from what the
/// camera offers. Shows [preview] when given; in landscape the record screen
/// shows it full screen instead.
class VideoPanel extends ConsumerStatefulWidget {
  const VideoPanel({super.key, this.preview});

  final Widget? preview;

  @override
  ConsumerState<VideoPanel> createState() => _VideoPanelState();
}

class _VideoPanelState extends ConsumerState<VideoPanel> {
  late final VideoCamera _camera;

  @override
  void initState() {
    super.initState();
    _camera = ref.read(cameraProvider);
  }

  Future<void> _save(VideoSettings settings) => ref.read(videoSettingsProvider.notifier).save(settings);

  Future<void> _allow() async {
    await _camera.requestAccess();
    ref.invalidate(cameraCapabilitiesProvider);
  }

  Future<T?> _pick<T>(String title, List<(T, String)> options, T selected) => showModalBottomSheet<T>(
    context: context,
    isScrollControlled: true,
    builder: (context) => SafeArea(
      child: ConstrainedBox(
        constraints: BoxConstraints(maxHeight: MediaQuery.sizeOf(context).height * 0.7),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
              child: Text(title, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
            ),
            Flexible(
              child: ListView(
                shrinkWrap: true,
                children: [
                  for (final (value, label) in options)
                    ListTile(
                      title: Text(
                        label,
                        style: mono(size: 14, color: value == selected ? Palette.foreground : Palette.mutedForeground),
                      ),
                      trailing: value == selected ? const Icon(Icons.check_circle, size: 20, color: Palette.hud) : null,
                      onTap: () => Navigator.pop(context, value),
                    ),
                ],
              ),
            ),
            const SizedBox(height: 8),
          ],
        ),
      ),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final recorder = ref.watch(recorderProvider);
    final locked = recorder.recording || recorder.starting;
    final settings = ref.watch(videoSettingsProvider).value;
    final enabled = settings?.enabled ?? false;
    final capabilities = enabled ? ref.watch(cameraCapabilitiesProvider) : null;

    return Panel(
      title: 'Video',
      meta: enabled && capabilities?.value != null && settings != null
          ? '${capabilities!.value!.codec} · ${settings.height}p${settings.fps}'
                '${settings.camera == 'ultraWide' ? ' · 0.5×' : ''}${settings.audio ? ' · audio' : ''}'
          : null,
      actions: Switch.adaptive(
        value: enabled,
        activeTrackColor: Palette.hud,
        onChanged: settings == null || locked ? null : (on) => _save(settings.copyWith(enabled: on)),
      ),
      child: !enabled || settings == null
          ? const Text(
              'Record the back camera with each session. Video uploads as it records, alongside GPS.',
              style: TextStyle(fontSize: 13, color: Palette.mutedForeground),
            )
          : switch (capabilities!) {
              AsyncError(:final error) => FormError('Could not read the camera: $error'),
              AsyncValue(value: final caps?) => _body(caps, settings, recorder, locked),
              _ => const Padding(padding: EdgeInsets.symmetric(vertical: 24), child: Loading()),
            },
    );
  }

  Widget _body(CameraCapabilities caps, VideoSettings saved, RecorderState recorder, bool locked) {
    switch (caps.access) {
      case CameraAccess.notDetermined:
        return Notice(
          'Mapache needs the camera to record video.',
          action: Btn(label: 'Allow camera', size: BtnSize.sm, variant: BtnVariant.outline, onPressed: _allow),
        );
      case CameraAccess.denied || CameraAccess.restricted:
        return Notice(
          'Camera access is off for Mapache. Allow it in Settings to record video.',
          tone: Tone.warning,
          action: const Btn(
            label: 'Open Settings',
            size: BtnSize.sm,
            variant: BtnVariant.outline,
            onPressed: Geolocator.openAppSettings,
          ),
        );
      case CameraAccess.authorized:
        break;
    }
    if (caps.formats.isEmpty) return const Notice('This phone has no back camera to record with.');

    final settings = saved.fitTo(caps.formats);
    if (settings != saved) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _save(settings));
    }
    final lenses = lensesOf(caps.formats);
    final onLens = caps.formats.where((f) => f.camera == settings.camera).toList();
    final format = onLens.firstWhere((f) => f.width == settings.width && f.height == settings.height);
    final uploads = ref.watch(videoUploadsProvider);
    final portrait = MediaQuery.orientationOf(context) == Orientation.portrait;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (widget.preview != null) ...[
          ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 320),
            child: Center(
              child: AspectRatio(
                aspectRatio: portrait ? format.height / format.width : format.width / format.height,
                child: ClipRRect(borderRadius: BorderRadius.circular(Radii.lg), child: widget.preview),
              ),
            ),
          ),
          const SizedBox(height: 16),
        ],
        if (lenses.length > 1) ...[
          LabeledField(
            label: 'Camera',
            child: _Select(
              value: lensLabel(settings.camera),
              enabled: !locked,
              onTap: () async {
                final picked = await _pick('Camera', [for (final l in lenses) (l, lensLabel(l))], settings.camera);
                if (picked == null || picked == settings.camera) return;
                await _save(settings.copyWith(camera: picked).fitTo(caps.formats));
              },
            ),
          ),
          const SizedBox(height: 12),
        ],
        Row(
          children: [
            Expanded(
              child: LabeledField(
                label: 'Resolution',
                child: _Select(
                  value: '${format.label} · ${format.aspect}',
                  enabled: !locked,
                  onTap: () async {
                    final picked = await _pick('Resolution', [
                      for (final f in onLens) (f, '${f.label} · ${f.aspect} · up to ${f.frameRates.last} fps'),
                    ], format);
                    if (picked == null) return;
                    await _save(
                      settings.copyWith(
                        width: picked.width,
                        height: picked.height,
                        fps: VideoSettings.fitFps(picked, settings.fps),
                      ),
                    );
                  },
                ),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: LabeledField(
                label: 'Frame rate',
                child: _Select(
                  value: '${settings.fps} fps',
                  enabled: !locked,
                  onTap: () async {
                    final picked = await _pick('Frame rate', [
                      for (final r in format.frameRates) (r, '$r fps'),
                    ], settings.fps);
                    if (picked != null) await _save(settings.copyWith(fps: picked));
                  },
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 12),
        Row(
          children: [
            const Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Audio', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
                  Text(
                    'Record sound from the microphone with the video.',
                    style: TextStyle(fontSize: 13, color: Palette.mutedForeground),
                  ),
                ],
              ),
            ),
            Switch.adaptive(
              value: settings.audio,
              activeTrackColor: Palette.hud,
              onChanged: locked ? null : (on) => _save(settings.copyWith(audio: on)),
            ),
          ],
        ),
        const SizedBox(height: 12),
        Row(
          children: [
            const Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Stabilization', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
                  Text(
                    'Smooth out shake. Crops the edges slightly.',
                    style: TextStyle(fontSize: 13, color: Palette.mutedForeground),
                  ),
                ],
              ),
            ),
            Switch.adaptive(
              value: settings.stabilize,
              activeTrackColor: Palette.hud,
              onChanged: locked ? null : (on) => _save(settings.copyWith(stabilize: on)),
            ),
          ],
        ),
        const SizedBox(height: 12),
        Row(
          children: [
            const Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Live video', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
                  Text(
                    'Stream to the web while recording.',
                    style: TextStyle(fontSize: 13, color: Palette.mutedForeground),
                  ),
                ],
              ),
            ),
            Switch.adaptive(
              value: settings.live,
              activeTrackColor: Palette.hud,
              onChanged: locked ? null : (on) => _save(settings.copyWith(live: on)),
            ),
          ],
        ),
        const SizedBox(height: 16),
        StatGrid(
          cells: [
            ('Recorded', '${recorder.videoSegments}'),
            ('Uploaded', '${uploads.uploaded}'),
            ('Waiting', '${uploads.pending}'),
          ],
        ),
        const SizedBox(height: 12),
        Align(
          alignment: Alignment.centerLeft,
          child: Btn(
            label: 'View segments',
            leading: Icons.list_alt,
            size: BtnSize.sm,
            variant: BtnVariant.outline,
            onPressed: () => openPage(context, title: 'Video segments', child: const SegmentsList()),
          ),
        ),
        if (recorder.videoError != null) ...[const SizedBox(height: 12), FormError(recorder.videoError!)],
        if (recorder.liveError != null) ...[const SizedBox(height: 12), FormError(recorder.liveError!)],
        if (uploads.error != null) ...[
          const SizedBox(height: 12),
          uploads.refused ? FormError(uploads.error!) : Notice(uploads.error!, tone: Tone.warning),
        ],
      ],
    );
  }
}

class _Select extends StatelessWidget {
  const _Select({required this.value, required this.enabled, required this.onTap});

  final String value;
  final bool enabled;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Opacity(
    opacity: enabled ? 1 : 0.6,
    child: Material(
      color: Palette.inputFill,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(Radii.md),
        side: const BorderSide(color: Palette.borderStrong),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(Radii.md),
        onTap: enabled ? onTap : null,
        child: SizedBox(
          height: 40,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Row(
              children: [
                Expanded(child: Text(value, style: mono(size: 14))),
                const Icon(Icons.unfold_more, size: 16, color: Palette.mutedForeground),
              ],
            ),
          ),
        ),
      ),
    ),
  );
}

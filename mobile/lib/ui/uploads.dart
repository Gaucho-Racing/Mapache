import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/network.dart';
import '../providers.dart';
import '../telemetry/backlog.dart';
import '../telemetry/mqtt_uploader.dart';
import '../telemetry/outbox.dart';
import '../telemetry/recorder.dart';
import '../telemetry/throughput.dart';
import '../video/video_uploads.dart';
import 'kit.dart';
import 'motion.dart';
import 'theme.dart';

/// Ordered from most to least in need of attention, so a session shows the
/// worst of its signals and video.
enum UploadPhase {
  blocked("Can't upload", Tone.critical, Icons.error_outline),
  offline('Offline', Tone.warning, Icons.cloud_off_outlined),
  uploading('Uploading', Tone.good, Icons.cloud_upload_outlined),
  queued('Queued', Tone.muted, Icons.schedule),
  done('Uploaded', Tone.good, Icons.cloud_done_outlined);

  const UploadPhase(this.label, this.tone, this.icon);

  final String label;
  final Tone tone;
  final IconData icon;

  StatusLabel get status => StatusLabel(tone: tone, label: label, icon: icon);

  static UploadPhase worst(Iterable<UploadPhase> phases) =>
      phases.fold(UploadPhase.done, (a, b) => a.index <= b.index ? a : b);
}

/// Decides which uploads to list: everything still on the phone or on its
/// way, plus anything seen finishing for a minute after, so a card does not
/// vanish the moment it completes. Work already finished when first seen is
/// never listed.
class FinishedFilter {
  static const grace = Duration(minutes: 1);

  final _unfinished = <String>{};
  final _finishedAt = <String, DateTime>{};

  bool shows(String id, {required bool finished}) {
    if (!finished) {
      _unfinished.add(id);
      _finishedAt.remove(id);
      return true;
    }
    if (_unfinished.remove(id)) _finishedAt[id] = DateTime.now();
    final at = _finishedAt[id];
    return at != null && DateTime.now().difference(at) < grace;
  }
}

/// Rebuilds every second while visible, for rates and progress that change
/// too often to watch.
mixin Ticking<T extends StatefulWidget> on State<T> {
  Timer? _ticker;

  void onTick() => setState(() {});

  @override
  void initState() {
    super.initState();
    _ticker = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && TickerMode.valuesOf(context).enabled) onTick();
    });
  }

  @override
  void dispose() {
    _ticker?.cancel();
    super.dispose();
  }
}

/// A panel whose header wraps instead of clipping: a title with a line of
/// detail under it, and a status on the right.
class StatusCard extends StatelessWidget {
  const StatusCard({super.key, required this.title, this.subtitle, this.status, required this.children});

  final String title;
  final String? subtitle;
  final Widget? status;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.all(16),
    decoration: BoxDecoration(
      color: Palette.panel,
      borderRadius: BorderRadius.circular(Radii.xl),
      border: Border.all(color: Palette.border),
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
                  if (subtitle != null) ...[
                    const SizedBox(height: 2),
                    Text(subtitle!, style: mono(size: 12, color: Palette.mutedForeground)),
                  ],
                ],
              ),
            ),
            Swap(
              id: status?.runtimeType,
              child: status == null ? null : Padding(padding: const EdgeInsets.only(left: 12), child: status),
            ),
          ],
        ),
        if (children.isNotEmpty) const SizedBox(height: 14),
        ...children,
      ],
    ),
  );
}

/// A labelled bar with a status and a line of numbers under it.
class ProgressLine extends StatelessWidget {
  const ProgressLine({super.key, required this.label, this.status, required this.value, required this.detail});

  final String label;
  final Widget? status;

  /// From 0 to 1, or null while there is nothing to measure yet.
  final double? value;
  final String detail;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Row(
        children: [
          Expanded(
            child: Text(label, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w500)),
          ),
          Swap(child: status),
        ],
      ),
      const SizedBox(height: 8),
      ProgressBar(value: value),
      const SizedBox(height: 6),
      Text(detail, style: mono(size: 12, color: Palette.mutedForeground)),
    ],
  );
}

class ProgressBar extends StatelessWidget {
  const ProgressBar({super.key, required this.value});

  final double? value;

  @override
  Widget build(BuildContext context) => AnimatedBar(value: value, color: Palette.hud, track: Palette.muted);
}

/// A row in a panel that opens a page.
class LinkRow extends StatelessWidget {
  const LinkRow({super.key, required this.icon, required this.title, required this.detail, required this.onTap});

  final IconData icon;
  final String title;
  final String detail;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      child: Row(
        children: [
          Icon(icon, size: 18, color: Palette.mutedForeground),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w500)),
                const SizedBox(height: 2),
                Text(detail, style: mono(size: 12, color: Palette.mutedForeground)),
              ],
            ),
          ),
          const SizedBox(width: 8),
          const Icon(Icons.chevron_right, size: 18, color: Palette.subtleForeground),
        ],
      ),
    ),
  );
}

/// Where a video's upload stands, from its own state and what is running.
UploadPhase videoPhase({
  required Set<String> ids,
  required bool problem,
  required int pending,
  required int rejected,
  required bool recording,
  required bool online,
  required VideoUploadsState uploads,
  required UploadMeters meters,
}) {
  if (problem) return UploadPhase.blocked;
  if (pending == 0) {
    if (rejected > 0) return UploadPhase.blocked;
    return recording ? UploadPhase.uploading : UploadPhase.done;
  }
  if (uploads.refused) return UploadPhase.blocked;
  if (!online) return UploadPhase.offline;
  if (recording || meters.videoFiles.values.any((f) => ids.contains(f.videoId))) return UploadPhase.uploading;
  return UploadPhase.queued;
}

/// Where one vehicle's saved readings stand.
UploadPhase signalsPhase({
  required Scope scope,
  required int pending,
  required bool active,
  required NetworkState network,
  required RecorderState recorder,
  required BacklogState backlog,
}) {
  final link = recorder.recording && recorder.vehicleId == scope.vehicleId
      ? recorder.link
      : backlog.scope == scope
      ? backlog.link
      : null;
  if (pending == 0 && !active) return UploadPhase.done;
  if (link == LinkState.refused || backlog.blocked.containsKey(scope)) return UploadPhase.blocked;
  if (!network.online) return UploadPhase.offline;
  if (link == LinkState.connected) return UploadPhase.uploading;
  if (link != null) return UploadPhase.offline;
  return UploadPhase.queued;
}

/// Vehicle names in the selected organization, by id.
Map<String, Vehicle> vehiclesById(WidgetRef ref) {
  final org = ref.watch(selectedOrgProvider).value;
  if (org == null) return const {};
  return {for (final v in ref.watch(vehiclesProvider(org.id)).value ?? const <Vehicle>[]) v.id: v};
}

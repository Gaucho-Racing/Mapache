import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../providers.dart';
import '../video/video_store.dart';
import '../video/video_uploads.dart';
import 'kit.dart';
import 'nav.dart';
import 'theme.dart';

typedef _VideoSegments = ({LocalVideo video, List<LocalSegment> segments});

/// Every video on this phone and the state of each of its segments: what has
/// uploaded, what is waiting, what is retrying and why.
class SegmentsList extends ConsumerStatefulWidget {
  const SegmentsList({super.key});

  @override
  ConsumerState<SegmentsList> createState() => _SegmentsListState();
}

class _SegmentsListState extends ConsumerState<SegmentsList> {
  late Future<List<_VideoSegments>> _load = _read();

  Future<List<_VideoSegments>> _read() async {
    final store = ref.read(videoStoreProvider);
    final videos = (await store.videos()).reversed;
    return [for (final v in videos) (video: v, segments: await store.segments(v.localId))];
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(videoUploadsProvider.select((s) => s.revision), (_, _) => setState(() => _load = _read()));
    final uploads = ref.watch(videoUploadsProvider);
    return FutureBuilder(
      future: _load,
      builder: (context, snapshot) {
        final data = snapshot.data;
        if (snapshot.hasError) return Padding(padding: const EdgeInsets.all(16), child: FormError('${snapshot.error}'));
        if (data == null) return const Padding(padding: EdgeInsets.only(top: 64), child: Loading());
        return ListView(
          padding: pagePadding(context, const EdgeInsets.fromLTRB(16, 8, 16, 24)),
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    uploads.uploading
                        ? 'Uploading · ${uploads.pending} waiting'
                        : '${uploads.pending} waiting to upload',
                    style: mono(size: 13, color: Palette.mutedForeground),
                  ),
                ),
                Btn(
                  label: 'Retry now',
                  leading: Icons.refresh,
                  size: BtnSize.sm,
                  variant: BtnVariant.outline,
                  onPressed: uploads.pending == 0 ? null : () => ref.read(videoUploadsProvider.notifier).kick(),
                ),
              ],
            ),
            if (uploads.error != null) ...[
              const SizedBox(height: 12),
              uploads.refused ? FormError(uploads.error!) : Notice(uploads.error!, tone: Tone.warning),
            ],
            const SizedBox(height: 16),
            if (data.isEmpty)
              const Notice('No video recorded on this phone yet.')
            else
              for (final (i, entry) in data.indexed) ...[
                if (i > 0) const SizedBox(height: 16),
                _VideoCard(video: entry.video, segments: entry.segments),
              ],
          ],
        );
      },
    );
  }
}

class _VideoCard extends StatelessWidget {
  const _VideoCard({required this.video, required this.segments});

  final LocalVideo video;
  final List<LocalSegment> segments;

  @override
  Widget build(BuildContext context) {
    final uploaded = segments.where((s) => s.status == SegmentStatus.uploaded).length;
    final status = switch (video) {
      LocalVideo(problem: _?) => const StatusLabel(tone: Tone.critical, label: 'Stopped', icon: Icons.error),
      LocalVideo(recording: true) => const StatusLabel(tone: Tone.critical, label: 'Recording', icon: Icons.circle),
      _ when uploaded == segments.length && video.initDone && video.finished => const StatusLabel(
        tone: Tone.good,
        label: 'Uploaded',
        icon: Icons.check_circle,
      ),
      _ => const StatusLabel(tone: Tone.warning, label: 'Uploading', icon: Icons.cloud_upload_outlined),
    };
    return Panel(
      title: _dateTime(video.startedAtUs),
      meta: '$uploaded/${segments.length} · ${video.codec} · ${video.width}×${video.height}',
      actions: status,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (video.problem != null) ...[FormError(video.problem!), const SizedBox(height: 12)],
          _Row(
            label: 'init',
            detail: video.initSize == null ? '' : _size(video.initSize!),
            status: video.initDone
                ? const StatusLabel(tone: Tone.good, label: 'Uploaded', icon: Icons.check_circle)
                : const StatusLabel(tone: Tone.muted, label: 'Waiting', icon: Icons.schedule),
          ),
          for (final s in segments) ...[
            const Divider(height: 17),
            _Row(
              label: s.seq.toString().padLeft(4, '0'),
              detail: '${_time(s.startedAtUs)} · ${(s.durationUs / 1e6).toStringAsFixed(1)}s · ${_size(s.sizeBytes)}',
              status: switch (s.status) {
                SegmentStatus.uploaded => const StatusLabel(
                  tone: Tone.good,
                  label: 'Uploaded',
                  icon: Icons.check_circle,
                ),
                SegmentStatus.waiting => const StatusLabel(tone: Tone.muted, label: 'Waiting', icon: Icons.schedule),
                SegmentStatus.retrying => StatusLabel(
                  tone: Tone.warning,
                  label: 'Retrying · ${s.attempts}',
                  icon: Icons.sync,
                ),
                SegmentStatus.rejected => const StatusLabel(tone: Tone.critical, label: 'Refused', icon: Icons.error),
              },
              error: s.status == SegmentStatus.uploaded ? null : s.lastError,
            ),
          ],
        ],
      ),
    );
  }

  static String _two(int n) => n.toString().padLeft(2, '0');

  static String _time(int us) {
    final t = DateTime.fromMicrosecondsSinceEpoch(us);
    return '${_two(t.hour)}:${_two(t.minute)}:${_two(t.second)}';
  }

  static String _dateTime(int us) {
    final t = DateTime.fromMicrosecondsSinceEpoch(us);
    return '${t.year}-${_two(t.month)}-${_two(t.day)} ${_time(us)}';
  }

  static String _size(int bytes) =>
      bytes >= 1 << 20 ? '${(bytes / (1 << 20)).toStringAsFixed(1)} MB' : '${(bytes / 1024).toStringAsFixed(0)} KB';
}

class _Row extends StatelessWidget {
  const _Row({required this.label, required this.detail, required this.status, this.error});

  final String label;
  final String detail;
  final Widget status;
  final String? error;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Row(
        children: [
          SizedBox(width: 44, child: Text(label, style: mono(size: 13))),
          Expanded(
            child: Text(detail, style: mono(size: 12, color: Palette.mutedForeground)),
          ),
          status,
        ],
      ),
      if (error != null)
        Padding(
          padding: const EdgeInsets.only(left: 44, top: 4),
          child: Text(error!, style: const TextStyle(fontSize: 12, color: Palette.mutedForeground)),
        ),
    ],
  );
}

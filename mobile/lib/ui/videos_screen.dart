import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/network.dart';
import '../providers.dart';
import '../telemetry/throughput.dart';
import '../video/video_store.dart';
import '../video/video_uploads.dart';
import 'format.dart';
import 'kit.dart';
import 'motion.dart';
import 'nav.dart';
import 'theme.dart';
import 'uploads.dart';

typedef _Video = ({LocalVideo video, List<LocalSegment> segments});

/// Every video on this phone, newest first. Uploaded segments fold into one
/// line; what is uploading shows its progress, and what waits is listed.
class VideosScreen extends ConsumerStatefulWidget {
  const VideosScreen({super.key});

  @override
  ConsumerState<VideosScreen> createState() => _VideosScreenState();
}

class _VideosScreenState extends ConsumerState<VideosScreen> with Ticking {
  List<_Video>? _videos;
  Object? _error;
  bool _loading = false;
  bool _again = false;

  @override
  void initState() {
    super.initState();
    unawaited(_reload());
  }

  Future<void> _reload() async {
    if (_loading) {
      _again = true;
      return;
    }
    _loading = true;
    try {
      do {
        _again = false;
        final store = ref.read(videoStoreProvider);
        final videos = (await store.videos()).reversed.toList();
        final loaded = [for (final v in videos) (video: v, segments: await store.segments(v.localId))];
        if (mounted) {
          setState(() {
            _videos = loaded;
            _error = null;
          });
        }
      } while (_again && mounted);
    } on Exception catch (e) {
      if (mounted) setState(() => _error = e);
    } finally {
      _loading = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(videoUploadsProvider.select((s) => s.revision), (_, _) => unawaited(_reload()));
    final uploads = ref.watch(videoUploadsProvider);
    final online = ref.watch(networkProvider.select((s) => s.online));
    final meters = ref.read(uploadMetersProvider);
    final vehicles = vehiclesById(ref);
    final videos = _videos;

    return RefreshIndicator(
      color: Palette.foreground,
      backgroundColor: Palette.panelRaised,
      onRefresh: _reload,
      child: ListView(
        padding: pagePadding(context, const EdgeInsets.fromLTRB(16, 8, 16, 24)),
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          if (videos != null) _Summary(videos: videos, uploads: uploads, meters: meters),
          const SizedBox(height: 16),
          if (_error case final error?)
            FormError('Could not read videos: $error')
          else if (videos == null)
            const Padding(padding: EdgeInsets.only(top: 64), child: Loading())
          else if (videos.isEmpty)
            const Notice('No video recorded on this phone yet.')
          else
            RevealColumn(
              children: [
                for (final (i, entry) in videos.indexed)
                  Padding(
                    key: ValueKey(entry.video.localId),
                    padding: EdgeInsets.only(top: i == 0 ? 0 : 12),
                    child: _VideoCard(
                      video: entry.video,
                      segments: entry.segments,
                      vehicle: vehicles[entry.video.scope.vehicleId],
                      online: online,
                      uploads: uploads,
                      meters: meters,
                      onRetry: () async {
                        await ref.read(videoStoreProvider).clearProblem(entry.video.localId);
                        ref.read(videoUploadsProvider.notifier)
                          ..changed()
                          ..kick();
                      },
                    ),
                  ),
              ],
            ),
        ],
      ),
    );
  }
}

class _Summary extends ConsumerWidget {
  const _Summary({required this.videos, required this.uploads, required this.meters});

  final List<_Video> videos;
  final VideoUploadsState uploads;
  final UploadMeters meters;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final waiting = [for (final v in videos) ...v.segments.where((s) => s.uploadedAtUs == null && !s.rejected)];
    final left = waiting.fold(0, (n, s) => n + s.sizeBytes) - meters.videoInFlight;
    return Panel(
      title: 'Uploads',
      actions: Btn(
        label: 'Retry now',
        leading: Icons.refresh,
        size: BtnSize.sm,
        variant: BtnVariant.outline,
        onPressed: waiting.isEmpty ? null : () => ref.read(videoUploadsProvider.notifier).kick(),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          StatGrid(
            cells: [
              ('Speed', byteRate(meters.videoBytes.perSecond)),
              ('On phone', waiting.isEmpty ? 'None' : '${count(waiting.length)} · ${bytes(left)}'),
              ('Time left', eta(meters.videoBytes.eta(left))),
            ],
          ),
          Reveal(
            child: uploads.error == null
                ? null
                : Padding(
                    padding: const EdgeInsets.only(top: 12),
                    child: uploads.refused ? FormError(uploads.error!) : Notice(uploads.error!, tone: Tone.warning),
                  ),
          ),
        ],
      ),
    );
  }
}

class _VideoCard extends StatefulWidget {
  const _VideoCard({
    required this.video,
    required this.segments,
    required this.vehicle,
    required this.online,
    required this.uploads,
    required this.meters,
    required this.onRetry,
  });

  final LocalVideo video;
  final List<LocalSegment> segments;
  final Vehicle? vehicle;
  final bool online;
  final VideoUploadsState uploads;
  final UploadMeters meters;
  final VoidCallback onRetry;

  @override
  State<_VideoCard> createState() => _VideoCardState();
}

class _VideoCardState extends State<_VideoCard> {
  static const _preview = 8;

  bool _showUploaded = false;
  bool _showAllWaiting = false;

  @override
  Widget build(BuildContext context) {
    final video = widget.video;
    final segments = widget.segments;
    final files = widget.meters.videoFilesOf(video.localId);
    final inFlight = {for (final f in files) f.seq};
    final uploaded = segments.where((s) => s.status == SegmentStatus.uploaded).toList();
    final refused = segments.where((s) => s.status == SegmentStatus.rejected).toList();
    final waiting = segments.where((s) => s.uploadedAtUs == null && !s.rejected && !inFlight.contains(s.seq)).toList();
    final initSize = video.initSize ?? 0;
    final total = segments.fold<int>(initSize, (n, s) => n + s.sizeBytes);
    final done =
        uploaded.fold<int>(video.initDone ? initSize : 0, (n, s) => n + s.sizeBytes) +
        files.fold<int>(0, (n, f) => n + f.sent);
    final left = total - done - refused.fold<int>(0, (n, s) => n + s.sizeBytes);
    final phase = videoPhase(
      ids: {video.localId},
      problem: video.problem != null,
      pending: waiting.length + files.length,
      rejected: refused.length,
      recording: video.recording,
      online: widget.online,
      uploads: widget.uploads,
      meters: widget.meters,
    );
    final speed = widget.meters.videoBytes.perSecond;
    final started = DateTime.fromMicrosecondsSinceEpoch(video.startedAtUs);
    final length = Duration(
      microseconds: (video.endedAtUs ?? DateTime.now().microsecondsSinceEpoch) - video.startedAtUs,
    );
    final shown = _showAllWaiting ? waiting : waiting.take(_preview).toList();

    return StatusCard(
      title: widget.vehicle?.name ?? 'Video',
      subtitle: [
        if (video.part > 1) 'Part ${video.part}',
        clock(started),
        elapsed(length),
        '${video.width}×${video.height} ${video.codec}',
      ].join(' · '),
      status: video.recording ? const Tag('Recording', variant: BadgeVariant.live, icon: Icons.circle) : phase.status,
      children: [
        RevealColumn(
          children: [
            ProgressLine(
              key: const ValueKey('progress'),
              label: total == 0 ? 'Nothing recorded yet' : '${(done * 100 / total).floor()}% uploaded',
              value: total == 0 ? null : done / total,
              detail: [
                '${bytes(done)} of ${bytes(total)} · ${uploaded.length} of ${segments.length} segments',
                if (phase == UploadPhase.uploading && left > 0)
                  '${byteRate(speed)} · ${eta(widget.meters.videoBytes.eta(left))} left',
              ].join('\n'),
            ),
            if (video.problem case final problem?)
              _gap(
                'problem',
                Notice(
                  problem,
                  tone: Tone.critical,
                  action: Btn(
                    label: 'Try again',
                    variant: BtnVariant.outline,
                    size: BtnSize.sm,
                    onPressed: widget.onRetry,
                  ),
                ),
              ),
            if (uploaded.isNotEmpty)
              _gap(
                'uploaded',
                _UploadedGroup(
                  segments: uploaded,
                  expanded: _showUploaded,
                  onToggle: () => setState(() => _showUploaded = !_showUploaded),
                ),
              ),
            for (final file in files)
              _gap('file ${file.seq}', _UploadingFile(file: file, speed: speed / widget.meters.videoFiles.length)),
            if (!video.initDone && video.initSize != null && !inFlight.contains(null))
              _gap(
                'init',
                _SegmentRow(label: 'init', detail: bytes(video.initSize!), status: UploadPhase.queued.status),
              ),
            if (waiting.isNotEmpty) _gap('waiting', const SectionLabel('Waiting')),
            for (final (i, s) in shown.indexed)
              _row(
                'waiting ${s.seq}',
                first: i == 0,
                _SegmentRow.of(
                  s,
                  waitingStatus: phase == UploadPhase.offline ? UploadPhase.offline : UploadPhase.queued,
                ),
              ),
            if (waiting.length > _preview)
              Padding(
                key: const ValueKey('more'),
                padding: const EdgeInsets.only(top: 8),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Btn(
                    label: _showAllWaiting
                        ? 'Show fewer'
                        : 'Show ${waiting.length - _preview} more · '
                              '${bytes(waiting.skip(_preview).fold(0, (n, s) => n + s.sizeBytes))}',
                    variant: BtnVariant.ghost,
                    size: BtnSize.sm,
                    onPressed: () => setState(() => _showAllWaiting = !_showAllWaiting),
                  ),
                ),
              ),
            if (refused.isNotEmpty) _gap('refused', const SectionLabel('Refused')),
            for (final (i, s) in refused.indexed) _row('refused ${s.seq}', first: i == 0, _SegmentRow.of(s)),
          ],
        ),
      ],
    );
  }

  Widget _gap(String key, Widget child) =>
      Padding(key: ValueKey(key), padding: const EdgeInsets.only(top: 12), child: child);

  Widget _row(String key, Widget child, {required bool first}) => Column(
    key: ValueKey(key),
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [if (!first) const Divider(height: 17), child],
  );
}

class _UploadedGroup extends StatelessWidget {
  const _UploadedGroup({required this.segments, required this.expanded, required this.onToggle});

  final List<LocalSegment> segments;
  final bool expanded;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final size = segments.fold(0, (n, s) => n + s.sizeBytes);
    final first = segments.first.startedAtUs;
    final last = segments.last.startedAtUs + segments.last.durationUs;
    return Container(
      decoration: BoxDecoration(color: Palette.panelRaised, borderRadius: BorderRadius.circular(Radii.lg)),
      foregroundDecoration: BoxDecoration(
        borderRadius: BorderRadius.circular(Radii.lg),
        border: Border.all(color: Palette.border),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            onTap: onToggle,
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Row(
                children: [
                  const Icon(Icons.cloud_done_outlined, size: 16, color: Palette.good),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '${segments.length} uploaded · ${bytes(size)}',
                          style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w500),
                        ),
                        Text('${_time(first)}–${_time(last)}', style: mono(size: 12, color: Palette.mutedForeground)),
                      ],
                    ),
                  ),
                  AnimatedRotation(
                    turns: expanded ? 0.5 : 0,
                    duration: Motion.of(context, Motion.normal),
                    curve: Motion.curve,
                    child: const Icon(Icons.expand_more, size: 18, color: Palette.mutedForeground),
                  ),
                ],
              ),
            ),
          ),
          Reveal(
            child: expanded
                ? Padding(
                    padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        for (final (i, s) in segments.indexed) ...[
                          if (i > 0) const Divider(height: 17),
                          _SegmentRow.of(s),
                        ],
                      ],
                    ),
                  )
                : null,
          ),
        ],
      ),
    );
  }
}

class _UploadingFile extends StatelessWidget {
  const _UploadingFile({required this.file, required this.speed});

  final VideoFileProgress file;

  /// This file's share of the upload speed.
  final double speed;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.all(12),
    decoration: BoxDecoration(
      color: Palette.hud.withValues(alpha: 0.06),
      borderRadius: BorderRadius.circular(Radii.lg),
      border: Border.all(color: Palette.hud.withValues(alpha: 0.3)),
    ),
    child: ProgressLine(
      label: file.seq == null ? 'Uploading init' : 'Uploading segment ${_seq(file.seq!)}',
      status: UploadPhase.uploading.status,
      value: file.total == 0 ? null : file.sent / file.total,
      detail:
          '${bytes(file.sent)} of ${bytes(file.total)} · ${byteRate(speed)} · '
          '${eta(speed <= 0 ? null : Duration(milliseconds: ((file.total - file.sent) / speed * 1000).round()))} left',
    ),
  );
}

class _SegmentRow extends StatelessWidget {
  const _SegmentRow({required this.label, required this.detail, required this.status, this.error});

  factory _SegmentRow.of(LocalSegment s, {UploadPhase waitingStatus = UploadPhase.queued}) => _SegmentRow(
    label: _seq(s.seq),
    detail: '${_time(s.startedAtUs)} · ${(s.durationUs / 1e6).toStringAsFixed(1)}s · ${bytes(s.sizeBytes)}',
    status: switch (s.status) {
      SegmentStatus.uploaded => UploadPhase.done.status,
      SegmentStatus.waiting => waitingStatus.status,
      SegmentStatus.retrying => StatusLabel(tone: Tone.warning, label: 'Retry ${s.attempts}', icon: Icons.sync),
      SegmentStatus.rejected => UploadPhase.blocked.status,
    },
    error: s.status == SegmentStatus.uploaded ? null : s.lastError,
  );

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
          const SizedBox(width: 8),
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

String _seq(int seq) => seq.toString().padLeft(4, '0');

String _time(int us) {
  final t = DateTime.fromMicrosecondsSinceEpoch(us);
  String two(int n) => n.toString().padLeft(2, '0');
  return '${two(t.hour)}:${two(t.minute)}:${two(t.second)}';
}

void openVideos(BuildContext context) => openPage(context, title: 'Videos', child: const VideosScreen());

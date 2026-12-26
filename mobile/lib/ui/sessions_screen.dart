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
import '../video/video_store.dart';
import '../video/video_uploads.dart';
import 'format.dart';
import 'kit.dart';
import 'nav.dart';
import 'segments_screen.dart';
import 'theme.dart';

/// Ordered from most to least in need of attention, so a session shows the
/// worst of its signals and video.
enum UploadPhase {
  blocked("Can't upload", Tone.critical, Icons.error_outline),
  waiting('Waiting for connection', Tone.warning, Icons.cloud_off_outlined),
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

typedef _Saved = ({List<Recording> recordings, Map<String, VideoSummary> videos, int untracked});

/// Every recording on this phone, current and past, with how much of its
/// signals and video has uploaded, what is uploading now and what waits for
/// a connection, plus how fast it is all going.
class SessionsScreen extends ConsumerStatefulWidget {
  const SessionsScreen({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<SessionsScreen> createState() => _SessionsScreenState();
}

class _SessionsScreenState extends ConsumerState<SessionsScreen> {
  static const _tick = Duration(seconds: 1);
  static const _reloadEvery = 2;

  Timer? _timer;
  _Saved? _saved;
  Object? _error;
  int _ticks = 0;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    unawaited(_reload());
    _timer = Timer.periodic(_tick, (_) => _onTick());
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  void _onTick() {
    if (!mounted || !TickerMode.valuesOf(context).enabled) return;
    if (++_ticks % _reloadEvery == 0) {
      unawaited(_reload());
    } else {
      setState(() {});
    }
  }

  Future<void> _reload() async {
    if (_loading) return;
    _loading = true;
    try {
      final outbox = ref.read(outboxProvider);
      final saved = (
        recordings: await outbox.recordings(),
        videos: await ref.read(videoStoreProvider).summaries(),
        untracked: await outbox.untracked(),
      );
      if (mounted) {
        setState(() {
          _saved = saved;
          _error = null;
        });
      }
    } on Exception catch (e) {
      if (mounted) setState(() => _error = e);
    } finally {
      _loading = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final network = ref.watch(networkProvider);
    final recorder = ref.watch(recorderProvider);
    final backlog = ref.watch(backlogProvider);
    final uploads = ref.watch(videoUploadsProvider);
    final meters = ref.read(uploadMetersProvider);
    final vehicles = {for (final v in ref.watch(vehiclesProvider(widget.org.id)).value ?? const <Vehicle>[]) v.id: v};
    final saved = _saved;
    const gap = SizedBox(height: 16);

    final status = _Status(network: network, recorder: recorder, backlog: backlog, uploads: uploads, meters: meters);
    final children = <Widget>[
      _ConnectionPanel(network: network),
      gap,
      if (saved != null) ...[_UploadsPanel(saved: saved, meters: meters), gap],
      const SectionLabel('Sessions'),
      if (_error case final error?)
        FormError('Could not read sessions: $error')
      else if (saved == null)
        const Padding(padding: EdgeInsets.only(top: 32), child: Loading())
      else if (saved.recordings.isEmpty)
        const Notice('No sessions recorded on this phone yet.')
      else
        for (final (i, r) in saved.recordings.indexed) ...[
          if (i > 0) const SizedBox(height: 12),
          _SessionCard(recording: r, video: saved.videos[r.id], vehicle: vehicles[r.scope.vehicleId], status: status),
        ],
      if ((saved?.untracked ?? 0) > 0) ...[
        const SizedBox(height: 12),
        Notice(
          '${count(saved!.untracked)} readings from earlier recordings are on this phone. '
          '${network.online ? 'They upload in the background.' : 'They upload once the connection is back.'}',
          icon: Icons.cloud_queue,
        ),
      ],
      gap,
      RowGroup(
        children: [
          NavRow(
            icon: Icons.video_library_outlined,
            label: 'Video segments',
            detail: uploads.pending > 0 ? '${uploads.pending} waiting' : null,
            onTap: () => openPage(context, title: 'Video segments', child: const SegmentsList()),
          ),
        ],
      ),
    ];

    return MapachePage(
      title: 'Sessions',
      child: Builder(
        builder: (context) => RefreshIndicator(
          color: Palette.foreground,
          backgroundColor: Palette.panelRaised,
          onRefresh: () async {
            unawaited(ref.read(networkProvider.notifier).check());
            await _reload();
          },
          child: ListView(
            padding: pagePadding(context, const EdgeInsets.fromLTRB(16, 8, 16, 24)),
            physics: const AlwaysScrollableScrollPhysics(),
            children: children,
          ),
        ),
      ),
    );
  }
}

/// Works out where each session's uploads stand from what is running now.
class _Status {
  const _Status({
    required this.network,
    required this.recorder,
    required this.backlog,
    required this.uploads,
    required this.meters,
  });

  final NetworkState network;
  final RecorderState recorder;
  final BacklogState backlog;
  final VideoUploadsState uploads;
  final UploadMeters meters;

  bool active(Recording r) => recorder.recording && recorder.recordingId == r.id;

  LinkState? _link(Scope scope) {
    if (recorder.recording && recorder.vehicleId == scope.vehicleId) return recorder.link;
    if (backlog.scope == scope) return backlog.link;
    return null;
  }

  UploadPhase signals(Recording r) {
    final link = _link(r.scope);
    if (link == LinkState.refused || backlog.blocked.containsKey(r.scope)) {
      return r.pending == 0 && !active(r) ? UploadPhase.done : UploadPhase.blocked;
    }
    if (r.pending == 0 && !active(r)) return UploadPhase.done;
    if (!network.online) return UploadPhase.waiting;
    if (link == LinkState.connected) return UploadPhase.uploading;
    if (link != null) return UploadPhase.waiting;
    return UploadPhase.queued;
  }

  UploadPhase video(Recording r, VideoSummary v) {
    if (v.pending == 0) {
      if (v.problem != null || v.rejected > 0) return UploadPhase.blocked;
      return v.recording ? UploadPhase.uploading : UploadPhase.done;
    }
    if (v.problem != null || uploads.refused) return UploadPhase.blocked;
    if (!network.online) return UploadPhase.waiting;
    if (meters.videoFile?.videoId == r.id) return UploadPhase.uploading;
    if (v.recording) return UploadPhase.uploading;
    if (v.retrying > 0 && uploads.error != null && !uploads.uploading) return UploadPhase.waiting;
    return UploadPhase.queued;
  }
}

class _ConnectionPanel extends ConsumerWidget {
  const _ConnectionPanel({required this.network});

  final NetworkState network;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final checkedAt = network.checkedAt;
    return Panel(
      title: 'Connection',
      actions: network.online
          ? const StatusLabel(tone: Tone.good, label: 'Online', icon: Icons.cloud_done_outlined)
          : const StatusLabel(tone: Tone.warning, label: 'Offline', icon: Icons.cloud_off_outlined),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            network.online
                ? 'Connected to Mapache. Everything recorded uploads right away, along with anything saved while offline.'
                : 'Offline since ${clock(network.since)}. Recording still works: everything is saved on this '
                      'phone and uploads as soon as the connection is back.',
            style: const TextStyle(fontSize: 13, height: 1.45, color: Palette.mutedForeground),
          ),
          const SizedBox(height: 12),
          Row(
            children: [
              Expanded(
                child: Text(
                  checkedAt == null ? 'Not checked yet' : 'Checked ${ago(checkedAt)}',
                  style: mono(size: 12, color: Palette.mutedForeground),
                ),
              ),
              Btn(
                label: 'Check now',
                leading: Icons.refresh,
                variant: BtnVariant.outline,
                size: BtnSize.sm,
                busy: network.checking,
                onPressed: () => ref.read(networkProvider.notifier).check(),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _UploadsPanel extends StatelessWidget {
  const _UploadsPanel({required this.saved, required this.meters});

  final _Saved saved;
  final UploadMeters meters;

  @override
  Widget build(BuildContext context) {
    final signalsOnPhone = saved.recordings.fold(saved.untracked, (n, r) => n + r.pending);
    final videos = saved.videos.values;
    final segmentsOnPhone = videos.fold(0, (n, v) => n + v.pending);
    final file = meters.videoFile;
    final videoBytesLeft = videos.fold(0, (n, v) => n + v.pendingBytes) - (file?.sent ?? 0);
    const heading = TextStyle(fontSize: 13, fontWeight: FontWeight.w500);
    return Panel(
      title: 'Uploads',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const Text('Signals', style: heading),
          const SizedBox(height: 8),
          StatGrid(
            cells: [
              ('Rate', rate(meters.signals.perSecond)),
              ('Throughput', byteRate(meters.signalBytes.perSecond)),
              ('On phone', count(signalsOnPhone)),
              ('Time left', eta(meters.signals.eta(signalsOnPhone))),
            ],
          ),
          const SizedBox(height: 16),
          const Text('Video', style: heading),
          const SizedBox(height: 8),
          StatGrid(
            cells: [
              ('Speed', byteRate(meters.videoBytes.perSecond)),
              ('On phone', segmentsOnPhone == 0 ? '0' : '$segmentsOnPhone · ${bytes(videoBytesLeft)}'),
              ('Time left', eta(meters.videoBytes.eta(videoBytesLeft))),
            ],
          ),
          if (file != null) ...[
            const SizedBox(height: 12),
            _Progress(
              label: file.seq == null ? 'Uploading the first segment' : 'Uploading segment ${file.seq}',
              value: file.total == 0 ? null : file.sent / file.total,
              detail: '${bytes(file.sent)} of ${bytes(file.total)}',
            ),
          ],
        ],
      ),
    );
  }
}

class _SessionCard extends StatelessWidget {
  const _SessionCard({required this.recording, required this.video, required this.vehicle, required this.status});

  final Recording recording;
  final VideoSummary? video;
  final Vehicle? vehicle;
  final _Status status;

  @override
  Widget build(BuildContext context) {
    final r = recording;
    final v = video;
    final active = status.active(r);
    final signals = status.signals(r);
    final videoPhase = v == null ? null : status.video(r, v);
    final overall = UploadPhase.worst([signals, ?videoPhase]);
    final length = (r.endedAt ?? DateTime.now()).difference(r.startedAt);
    return Panel(
      title: vehicle?.name ?? 'Vehicle',
      meta: '${clock(r.startedAt)} · ${elapsed(length)}',
      actions: active ? const Tag('Recording', variant: BadgeVariant.live, icon: Icons.circle) : overall.status,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _Progress(
            label: 'Signals',
            phase: signals,
            value: r.collected == 0 ? (active ? null : 1) : r.sent / r.collected,
            detail: [
              '${count(r.sent)} of ${count(r.collected)} sent',
              if (r.pending > 0) '${count(r.pending)} on phone',
              if (r.dropped > 0) '${count(r.dropped)} dropped',
            ].join(' · '),
          ),
          if (v != null) ...[
            const SizedBox(height: 14),
            _Progress(
              label: 'Video',
              phase: videoPhase,
              value: v.segments == 0 ? (v.recording ? null : 1) : v.uploaded / v.segments,
              detail: [
                '${v.uploaded} of ${v.segments} segments',
                if (v.pending > 0) '${bytes(v.pendingBytes)} on phone' else bytes(v.bytes),
                if (v.rejected > 0) '${v.rejected} refused',
              ].join(' · '),
            ),
            if (v.problem case final problem?) ...[
              const SizedBox(height: 8),
              Text(problem, style: const TextStyle(fontSize: 12, color: Palette.mutedForeground)),
            ],
          ] else if (r.video && !active) ...[
            const SizedBox(height: 14),
            const Text(
              'Video from this session is no longer on the phone.',
              style: TextStyle(fontSize: 12, color: Palette.mutedForeground),
            ),
          ],
        ],
      ),
    );
  }
}

class _Progress extends StatelessWidget {
  const _Progress({required this.label, this.phase, required this.value, required this.detail});

  final String label;
  final UploadPhase? phase;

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
          if (phase case final phase?) phase.status,
        ],
      ),
      const SizedBox(height: 8),
      ClipRRect(
        borderRadius: BorderRadius.circular(2),
        child: LinearProgressIndicator(
          value: value?.clamp(0, 1),
          minHeight: 4,
          backgroundColor: Palette.muted,
          color: Palette.hud,
        ),
      ),
      const SizedBox(height: 6),
      Text(detail, style: mono(size: 12, color: Palette.mutedForeground)),
    ],
  );
}

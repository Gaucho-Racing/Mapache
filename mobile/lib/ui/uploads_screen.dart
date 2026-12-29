import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/network.dart';
import '../providers.dart';
import '../telemetry/backlog.dart';
import '../telemetry/outbox.dart';
import '../telemetry/recorder.dart';
import '../telemetry/throughput.dart';
import '../video/video_store.dart';
import '../video/video_uploads.dart';
import 'format.dart';
import 'kit.dart';
import 'motion.dart';
import 'nav.dart';
import 'signals_screen.dart';
import 'theme.dart';
import 'uploads.dart';
import 'videos_screen.dart';

typedef _Saved = ({List<Recording> recordings, Map<String, VideoSummary> videos, int untracked});

/// A recording, its video, or video recorded before recordings were tracked.
typedef _Recording = ({
  String id,
  Scope scope,
  DateTime startedAt,
  DateTime? endedAt,
  Recording? signals,
  VideoSummary? video,
});

typedef _Phases = ({UploadPhase? signals, UploadPhase? video});

/// What is still on this phone waiting to upload, recording by recording,
/// with the connection and how much is left.
class UploadsScreen extends ConsumerStatefulWidget {
  const UploadsScreen({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<UploadsScreen> createState() => _UploadsScreenState();
}

class _UploadsScreenState extends ConsumerState<UploadsScreen> with Ticking {
  final _filter = FinishedFilter();
  _Saved? _saved;
  Object? _error;
  int _ticks = 0;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    unawaited(_reload());
  }

  @override
  void onTick() {
    if (++_ticks % 2 == 0) {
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

  List<_Recording> _recordings(_Saved saved) {
    final recorded = {for (final r in saved.recordings) r.id};
    return [
      for (final r in saved.recordings)
        (id: r.id, scope: r.scope, startedAt: r.startedAt, endedAt: r.endedAt, signals: r, video: saved.videos[r.id]),
      for (final MapEntry(key: id, value: v) in saved.videos.entries)
        if (!recorded.contains(id))
          (id: id, scope: v.scope, startedAt: v.startedAt, endedAt: v.endedAt, signals: null, video: v),
    ]..sort((a, b) => b.startedAt.compareTo(a.startedAt));
  }

  @override
  Widget build(BuildContext context) {
    final network = ref.watch(networkProvider);
    final recorder = ref.watch(recorderProvider);
    final backlog = ref.watch(backlogProvider);
    final uploads = ref.watch(videoUploadsProvider);
    final meters = ref.read(uploadMetersProvider);
    final vehicles = vehiclesById(ref);
    final saved = _saved;

    final listed = <(_Recording, _Phases, bool)>[];
    for (final r in saved == null ? const <_Recording>[] : _recordings(saved)) {
      final active = recorder.recording && recorder.recordingId == r.id;
      final phases = (
        signals: r.signals == null
            ? null
            : signalsPhase(
                scope: r.signals!.scope,
                pending: r.signals!.pending,
                active: active,
                network: network,
                recorder: recorder,
                backlog: backlog,
              ),
        video: r.video == null
            ? null
            : videoPhase(
                ids: r.video!.parts,
                problem: r.video!.problem != null,
                pending: r.video!.pending,
                rejected: r.video!.rejected,
                recording: r.video!.recording,
                online: network.online,
                uploads: uploads,
                meters: meters,
              ),
      );
      final finished = !active && UploadPhase.worst([?phases.signals, ?phases.video]) == UploadPhase.done;
      if (_filter.shows(r.id, finished: finished)) listed.add((r, phases, active));
    }

    return MapachePage(
      title: 'Uploads',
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
            children: [
              _ConnectionPanel(network: network),
              const SizedBox(height: 16),
              _WaitingPanel(saved: saved, meters: meters, online: network.online),
              const SizedBox(height: 24),
              const SectionLabel('Recordings'),
              if (_error case final error?)
                FormError('Could not read recordings: $error')
              else if (saved == null)
                const Padding(padding: EdgeInsets.only(top: 32), child: Loading())
              else if (listed.isEmpty)
                const Notice('Everything recorded on this phone has uploaded.', tone: Tone.good)
              else
                RevealColumn(
                  children: [
                    for (final (i, (r, phases, active)) in listed.indexed)
                      Padding(
                        key: ValueKey(r.id),
                        padding: EdgeInsets.only(top: i == 0 ? 0 : 12),
                        child: _RecordingCard(
                          recording: r,
                          phases: phases,
                          vehicle: vehicles[r.scope.vehicleId],
                          active: active,
                        ),
                      ),
                  ],
                ),
            ],
          ),
        ),
      ),
    );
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
      child: Row(
        children: [
          Expanded(
            child: Text(
              [
                if (!network.online) 'Since ${clock(network.since)}',
                checkedAt == null ? 'Not checked yet' : 'Checked ${ago(checkedAt)}',
              ].join(' · '),
              style: mono(size: 12, color: Palette.mutedForeground),
            ),
          ),
          const SizedBox(width: 12),
          Btn(
            label: 'Check',
            leading: Icons.refresh,
            variant: BtnVariant.outline,
            size: BtnSize.sm,
            busy: network.checking,
            onPressed: () => ref.read(networkProvider.notifier).check(),
          ),
        ],
      ),
    );
  }
}

class _WaitingPanel extends StatelessWidget {
  const _WaitingPanel({required this.saved, required this.meters, required this.online});

  final _Saved? saved;
  final UploadMeters meters;
  final bool online;

  String _progress(String onPhone, RateMeter meter, String speed, int remaining) => [
    onPhone,
    if (!online) 'waiting for connection' else if (meter.perSecond > 0) ...[speed, '${eta(meter.eta(remaining))} left'],
  ].join(' · ');

  @override
  Widget build(BuildContext context) {
    final saved = this.saved;
    final signals = saved == null ? 0 : saved.recordings.fold(saved.untracked, (n, r) => n + r.pending);
    final videos = saved?.videos.values ?? const <VideoSummary>[];
    final segments = videos.fold(0, (n, v) => n + v.pending);
    final videoLeft = videos.fold(0, (n, v) => n + v.pendingBytes) - meters.videoInFlight;
    return Panel(
      title: 'On this phone',
      padded: false,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const Divider(height: 1),
          LinkRow(
            icon: Icons.sensors,
            title: 'Signals',
            detail: signals == 0
                ? 'Nothing waiting'
                : _progress('${count(signals)} waiting', meters.signals, rate(meters.signals.perSecond), signals),
            onTap: () => openSignals(context),
          ),
          const Divider(height: 1),
          LinkRow(
            icon: Icons.videocam_outlined,
            title: 'Videos',
            detail: segments == 0
                ? 'Nothing waiting'
                : _progress(
                    '${count(segments)} segments · ${bytes(videoLeft)} waiting',
                    meters.videoBytes,
                    byteRate(meters.videoBytes.perSecond),
                    videoLeft,
                  ),
            onTap: () => openVideos(context),
          ),
        ],
      ),
    );
  }
}

class _RecordingCard extends StatelessWidget {
  const _RecordingCard({required this.recording, required this.phases, required this.vehicle, required this.active});

  final _Recording recording;
  final _Phases phases;
  final Vehicle? vehicle;
  final bool active;

  @override
  Widget build(BuildContext context) {
    final r = recording.signals;
    final v = recording.video;
    final both = phases.signals != null && phases.video != null;
    final length = (recording.endedAt ?? DateTime.now()).difference(recording.startedAt);

    return StatusCard(
      title: vehicle?.name ?? 'Vehicle',
      subtitle: '${clock(recording.startedAt)} · ${elapsed(length)}',
      status: active
          ? const Tag('Recording', variant: BadgeVariant.live, icon: Icons.circle)
          : UploadPhase.worst([?phases.signals, ?phases.video]).status,
      children: [
        RevealColumn(
          children: [
            if (r != null)
              ProgressLine(
                key: const ValueKey('signals'),
                label: 'Signals',
                status: both ? phases.signals!.status : null,
                value: r.collected == 0 ? (active ? null : 1) : r.sent / r.collected,
                detail: [
                  '${count(r.sent)} of ${count(r.collected)} sent',
                  if (r.pending > 0) '${count(r.pending)} waiting',
                  if (r.dropped > 0) '${count(r.dropped)} dropped',
                ].join(' · '),
              ),
            if (v != null)
              GestureDetector(
                key: const ValueKey('video'),
                behavior: HitTestBehavior.opaque,
                onTap: () => openVideos(context),
                child: Padding(
                  padding: EdgeInsets.only(top: r == null ? 0 : 14),
                  child: ProgressLine(
                    label: 'Video',
                    status: both ? phases.video!.status : null,
                    value: v.bytes == 0 ? (v.recording ? null : 1) : (v.bytes - v.pendingBytes) / v.bytes,
                    detail: [
                      '${v.uploaded} of ${v.segments} segments',
                      if (v.pending > 0) '${bytes(v.pendingBytes)} waiting' else bytes(v.bytes),
                      if (v.rejected > 0) '${v.rejected} refused',
                    ].join(' · '),
                  ),
                ),
              ),
            if (v?.problem case final problem?)
              Padding(
                key: const ValueKey('problem'),
                padding: const EdgeInsets.only(top: 8),
                child: Text(problem, style: const TextStyle(fontSize: 12, color: Palette.mutedForeground)),
              ),
          ],
        ),
      ],
    );
  }
}

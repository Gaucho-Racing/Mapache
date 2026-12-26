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
typedef _Session = ({
  String id,
  Scope scope,
  DateTime startedAt,
  DateTime? endedAt,
  Recording? signals,
  VideoSummary? video,
});

/// Every session on this phone, current and past, with how much of its
/// signals and video has uploaded, plus the connection and upload totals.
class SessionsScreen extends ConsumerStatefulWidget {
  const SessionsScreen({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<SessionsScreen> createState() => _SessionsScreenState();
}

class _SessionsScreenState extends ConsumerState<SessionsScreen> with Ticking {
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

  List<_Session> _sessions(_Saved saved) {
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
    final sessions = saved == null ? const <_Session>[] : _sessions(saved);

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
            children: [
              _ConnectionPanel(network: network),
              const SizedBox(height: 16),
              _UploadsPanel(saved: saved, meters: meters, online: network.online),
              const SizedBox(height: 24),
              const SectionLabel('Sessions'),
              if (_error case final error?)
                FormError('Could not read sessions: $error')
              else if (saved == null)
                const Padding(padding: EdgeInsets.only(top: 32), child: Loading())
              else if (sessions.isEmpty)
                const Notice('No sessions recorded on this phone yet.')
              else
                RevealColumn(
                  children: [
                    for (final (i, s) in sessions.indexed)
                      Padding(
                        key: ValueKey(s.id),
                        padding: EdgeInsets.only(top: i == 0 ? 0 : 12),
                        child: _SessionCard(
                          session: s,
                          vehicle: vehicles[s.scope.vehicleId],
                          active: recorder.recording && recorder.recordingId == s.id,
                          network: network,
                          recorder: recorder,
                          backlog: backlog,
                          uploads: uploads,
                          meters: meters,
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

class _UploadsPanel extends StatelessWidget {
  const _UploadsPanel({required this.saved, required this.meters, required this.online});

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
      title: 'Uploads',
      padded: false,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const Divider(height: 1),
          LinkRow(
            icon: Icons.sensors,
            title: 'Signals',
            detail: signals == 0
                ? 'All uploaded'
                : _progress('${count(signals)} on phone', meters.signals, rate(meters.signals.perSecond), signals),
            onTap: () => openSignals(context),
          ),
          const Divider(height: 1),
          LinkRow(
            icon: Icons.videocam_outlined,
            title: 'Videos',
            detail: segments == 0
                ? 'All uploaded'
                : _progress(
                    '${count(segments)} segments · ${bytes(videoLeft)} on phone',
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

class _SessionCard extends StatelessWidget {
  const _SessionCard({
    required this.session,
    required this.vehicle,
    required this.active,
    required this.network,
    required this.recorder,
    required this.backlog,
    required this.uploads,
    required this.meters,
  });

  final _Session session;
  final Vehicle? vehicle;
  final bool active;
  final NetworkState network;
  final RecorderState recorder;
  final BacklogState backlog;
  final VideoUploadsState uploads;
  final UploadMeters meters;

  @override
  Widget build(BuildContext context) {
    final r = session.signals;
    final v = session.video;
    final signals = r == null
        ? null
        : signalsPhase(
            scope: r.scope,
            pending: r.pending,
            active: active,
            network: network,
            recorder: recorder,
            backlog: backlog,
          );
    final video = v == null
        ? null
        : videoPhase(
            id: session.id,
            problem: v.problem != null,
            pending: v.pending,
            rejected: v.rejected,
            recording: v.recording,
            online: network.online,
            uploads: uploads,
            meters: meters,
          );
    final both = signals != null && video != null;
    final length = (session.endedAt ?? DateTime.now()).difference(session.startedAt);

    return StatusCard(
      title: vehicle?.name ?? 'Vehicle',
      subtitle: '${clock(session.startedAt)} · ${elapsed(length)}',
      status: active
          ? const Tag('Recording', variant: BadgeVariant.live, icon: Icons.circle)
          : UploadPhase.worst([?signals, ?video]).status,
      children: [
        RevealColumn(
          children: [
            if (r != null)
              ProgressLine(
                key: const ValueKey('signals'),
                label: 'Signals',
                status: both ? signals.status : null,
                value: r.collected == 0 ? (active ? null : 1) : r.sent / r.collected,
                detail: [
                  '${count(r.sent)} of ${count(r.collected)} sent',
                  if (r.pending > 0) '${count(r.pending)} on phone',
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
                    status: both ? video.status : null,
                    value: v.bytes == 0 ? (v.recording ? null : 1) : (v.bytes - v.pendingBytes) / v.bytes,
                    detail: [
                      '${v.uploaded} of ${v.segments} segments',
                      if (v.pending > 0) '${bytes(v.pendingBytes)} on phone' else bytes(v.bytes),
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

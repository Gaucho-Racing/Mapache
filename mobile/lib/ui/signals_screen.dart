import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/network.dart';
import '../providers.dart';
import '../telemetry/backlog.dart';
import '../telemetry/mqtt_uploader.dart';
import '../telemetry/outbox.dart';
import '../telemetry/recorder.dart';
import 'format.dart';
import 'kit.dart';
import 'motion.dart';
import 'nav.dart';
import 'theme.dart';
import 'uploads.dart';

/// Signals saved on this phone by vehicle, where each stands, and how fast
/// they are going out.
class SignalsScreen extends ConsumerStatefulWidget {
  const SignalsScreen({super.key});

  @override
  ConsumerState<SignalsScreen> createState() => _SignalsScreenState();
}

class _SignalsScreenState extends ConsumerState<SignalsScreen> with Ticking {
  final _filter = FinishedFilter();
  final _seen = <Scope>{};
  Map<Scope, int>? _pending;
  int _ticks = 0;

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
    final pending = await ref.read(outboxProvider).pending();
    if (mounted) {
      setState(() {
        _pending = pending;
        _seen.addAll(pending.keys);
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final network = ref.watch(networkProvider);
    final recorder = ref.watch(recorderProvider);
    final backlog = ref.watch(backlogProvider);
    final meters = ref.read(uploadMetersProvider);
    final vehicles = vehiclesById(ref);
    final pending = _pending;
    final listed = [
      for (final scope in _seen)
        if (_filter.shows('${scope.deviceId}/${scope.vehicleId}', finished: (pending?[scope] ?? 0) == 0))
          (scope: scope, count: pending?[scope] ?? 0),
    ];
    final onPhone = pending?.values.fold(0, (n, c) => n + c) ?? 0;
    final link = recorder.recording ? recorder.link : backlog.link;
    final error = recorder.recording && recorder.link != LinkState.connected ? recorder.linkError : backlog.error;

    return RefreshIndicator(
      color: Palette.foreground,
      backgroundColor: Palette.panelRaised,
      onRefresh: _reload,
      child: ListView(
        padding: pagePadding(context, const EdgeInsets.fromLTRB(16, 8, 16, 24)),
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          Panel(
            title: 'Uploads',
            actions: _linkStatus(link, network),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                StatGrid(
                  cells: [
                    ('Rate', rate(meters.signals.perSecond)),
                    ('Throughput', byteRate(meters.signalBytes.perSecond)),
                  ],
                ),
                const SizedBox(height: 8),
                StatGrid(cells: [('On phone', count(onPhone)), ('Time left', eta(meters.signals.eta(onPhone)))]),
                const SizedBox(height: 12),
                Text(
                  '${count(meters.signals.total)} sent since the app opened · ${bytes(meters.signalBytes.total)}',
                  style: mono(size: 12, color: Palette.mutedForeground),
                ),
                Reveal(
                  child: error == null
                      ? null
                      : Padding(
                          padding: const EdgeInsets.only(top: 12),
                          child: Notice(error, tone: Tone.warning),
                        ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 24),
          const SectionLabel('On this phone'),
          if (pending == null)
            const Padding(padding: EdgeInsets.only(top: 32), child: Loading())
          else if (listed.isEmpty)
            const Notice('Every signal has uploaded.', tone: Tone.good)
          else
            RowGroup(
              children: [
                for (final (:scope, count: n) in listed)
                  SettingRow(
                    key: ValueKey(scope),
                    title: vehicles[scope.vehicleId]?.name ?? 'Vehicle',
                    description: Text('${count(n)} signals', style: mono(size: 12, color: Palette.mutedForeground)),
                    trailing: signalsPhase(
                      scope: scope,
                      pending: n,
                      active: recorder.recording && recorder.vehicleId == scope.vehicleId,
                      network: network,
                      recorder: recorder,
                      backlog: backlog,
                    ).status,
                  ),
              ],
            ),
        ],
      ),
    );
  }

  Widget _linkStatus(LinkState? link, NetworkState network) => switch (link) {
    _ when !network.online => UploadPhase.offline.status,
    LinkState.connected => const StatusLabel(tone: Tone.good, label: 'Connected', icon: Icons.check_circle_outline),
    LinkState.connecting ||
    LinkState.reconnecting => const StatusLabel(tone: Tone.warning, label: 'Connecting', icon: Icons.sync),
    LinkState.refused => UploadPhase.blocked.status,
    LinkState.stopped || null => const StatusLabel(tone: Tone.muted, label: 'Idle', icon: Icons.circle_outlined),
  };
}

void openSignals(BuildContext context) => openPage(context, title: 'Signals', child: const SignalsScreen());

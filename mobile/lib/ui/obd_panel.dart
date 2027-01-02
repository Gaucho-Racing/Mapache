import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/gateway.dart';
import '../obd/obd_plan.dart';
import '../obd/obd_settings.dart';
import '../obd/obd_source.dart';
import '../telemetry/recorder.dart';
import '../telemetry/signal.dart';
import 'format.dart' as format;
import 'kit.dart';
import 'theme.dart';

/// Turns reading the car on for the next recording, shows what its CAN
/// Databases will ask for, and while recording, what it answers.
class ObdPanel extends ConsumerWidget {
  const ObdPanel({super.key, required this.orgId, required this.vehicleId});

  final String orgId;
  final String vehicleId;

  static const _shownValues = 8;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final recorder = ref.watch(recorderProvider);
    final locked = recorder.recording || recorder.starting;
    final enabled = ref.watch(obdEnabledProvider).value;

    return Panel(
      title: 'OBD',
      actions: Switch.adaptive(
        value: enabled ?? false,
        activeTrackColor: Palette.hud,
        onChanged: enabled == null || locked ? null : (on) => ref.read(obdEnabledProvider.notifier).set(on),
      ),
      child: enabled != true
          ? const Text(
              'Read the car through an Apex OBD board with each session.',
              style: TextStyle(fontSize: 13, color: Palette.mutedForeground),
            )
          : _plan(ref, recorder),
    );
  }

  Widget _plan(WidgetRef ref, RecorderState recorder) {
    final provider = obdPlanProvider((orgId: orgId, vehicleId: vehicleId));
    return switch (ref.watch(provider)) {
      AsyncValue(value: final plan?) => _body(plan, recorder, () => ref.invalidate(provider)),
      AsyncError(:final error) => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [FormError(errorMessage(error)), const SizedBox(height: 12), _retry(() => ref.invalidate(provider))],
      ),
      _ => const Padding(padding: EdgeInsets.symmetric(vertical: 24), child: Loading()),
    };
  }

  Widget _retry(VoidCallback onPressed) =>
      Btn(label: 'Check again', size: BtnSize.sm, variant: BtnVariant.outline, onPressed: onPressed);

  Widget _body(ObdPlan plan, RecorderState recorder, VoidCallback reload) {
    if (plan.requests.isEmpty) {
      return Notice(
        'None of this vehicle\'s CAN Databases describe OBD answers. Add one that does to a CAN bus in Mapache on the web.',
        action: recorder.recording ? null : _retry(reload),
      );
    }
    final obd = recorder.obd;
    final values = _values(plan, recorder.latest);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final d in plan.databases)
          Padding(
            padding: const EdgeInsets.only(bottom: 4),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    d.name,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w500),
                  ),
                ),
                const SizedBox(width: 12),
                Text(
                  'v${d.version} · ${format.count(d.requestCount)} ${d.requestCount == 1 ? 'request' : 'requests'}',
                  style: mono(size: 12, color: Palette.mutedForeground),
                ),
              ],
            ),
          ),
        const SizedBox(height: 8),
        _status(recorder.recording, obd),
        if (obd != null && obd.asked > 0) ...[
          const SizedBox(height: 12),
          StatGrid(
            cells: [
              ('Asking', format.count(obd.asked)),
              ('Answered', format.count(obd.answered)),
              ('Rate', '${obd.rate}/s'),
            ],
          ),
        ],
        if (values.isNotEmpty) ...[
          const SizedBox(height: 12),
          for (final (signal, reading) in values.take(_shownValues)) _ValueRow(signal: signal, reading: reading),
          if (values.length > _shownValues)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(
                '${values.length - _shownValues} more recording',
                style: const TextStyle(fontSize: 12, color: Palette.mutedForeground),
              ),
            ),
        ],
      ],
    );
  }

  Widget _status(bool recording, ObdStatus? obd) {
    if (!recording || obd == null) {
      return const Notice('Join the board\'s Apex Wi-Fi network in Settings, then start recording.', icon: Icons.wifi);
    }
    return switch (obd.phase) {
      ObdPhase.loading => Notice(
        obd.error ?? 'Loading what to ask the car.',
        tone: obd.error == null ? Tone.muted : Tone.warning,
        icon: Icons.sync,
      ),
      ObdPhase.nothingToAsk => const Notice('This vehicle has nothing to ask over OBD.'),
      ObdPhase.connecting => const Notice(
        'Looking for the board. Join its Apex Wi-Fi network in Settings.',
        tone: Tone.warning,
        icon: Icons.wifi_find,
      ),
      ObdPhase.noObdBoard => const Notice(
        'Connected to the GPS board, but the OBD board is not on its network. Check that it is plugged into the car.',
        tone: Tone.warning,
      ),
      ObdPhase.findingCar => const Notice(
        'Waiting for the car to answer. Turn the ignition on.',
        tone: Tone.warning,
        icon: Icons.car_repair,
      ),
      ObdPhase.live => const Notice('Reading the car.', tone: Tone.good),
    };
  }

  /// What the car has answered, in the order it is asked.
  static List<(ObdSignal, Signal)> _values(ObdPlan plan, Map<String, Signal> latest) {
    final seen = <String>{};
    return [
      for (final r in plan.requests)
        for (final s in r.signals)
          if (latest[s.name] case final reading? when seen.add(s.name)) (s, reading),
    ];
  }
}

class _ValueRow extends StatelessWidget {
  const _ValueRow({required this.signal, required this.reading});

  final ObdSignal signal;
  final Signal reading;

  @override
  Widget build(BuildContext context) {
    final value = reading.value;
    final text = value == value.roundToDouble() ? value.toStringAsFixed(0) : value.toStringAsFixed(2);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        children: [
          Expanded(
            child: Text(
              signal.label,
              overflow: TextOverflow.ellipsis,
              style: mono(size: 12, color: Palette.mutedForeground),
            ),
          ),
          const SizedBox(width: 12),
          Text('$text${signal.unit.isEmpty ? '' : ' ${signal.unit}'}', style: mono(size: 13)),
        ],
      ),
    );
  }
}

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';
import 'package:material_ui/material_ui.dart';

import '../data/gateway.dart';
import '../data/models.dart';
import '../providers.dart';
import '../telemetry/mqtt_uploader.dart';
import '../telemetry/recorder.dart';
import '../telemetry/signal.dart';
import 'theme.dart';
import 'widgets.dart';

class RecordScreen extends ConsumerStatefulWidget {
  const RecordScreen({super.key, required this.org});

  final Organization org;

  @override
  ConsumerState<RecordScreen> createState() => _RecordScreenState();
}

class _RecordScreenState extends ConsumerState<RecordScreen> {
  String? _vehicleId;

  @override
  Widget build(BuildContext context) {
    final phone = ref.watch(thisPhoneProvider(widget.org.id));
    final vehicles = ref.watch(vehiclesProvider(widget.org.id));
    final keys = ref.watch(storedKeysProvider(widget.org.id));
    final recorder = ref.watch(recorderProvider);

    return switch ((phone, vehicles, keys)) {
      (AsyncError(:final error), _, _) ||
      (_, AsyncError(:final error), _) ||
      (_, _, AsyncError(:final error)) => Centered(child: Message(errorMessage(error))),
      (AsyncData(value: final device), AsyncData(value: final allVehicles), AsyncData(value: final held)) => _build(
        context,
        device,
        allVehicles,
        held,
        recorder,
      ),
      _ => const Loading(),
    };
  }

  Widget _build(
    BuildContext context,
    Device? device,
    List<Vehicle> allVehicles,
    Set<String> held,
    RecorderState recorder,
  ) {
    if (device == null) {
      return const Centered(
        child: Message('Register this phone on the This phone tab before recording.', tone: Tone.muted),
      );
    }
    final linked = {for (final c in device.connections) c.vehicleId};
    final choices = allVehicles.where((v) => linked.contains(v.id) && held.contains(v.id) && !v.archived).toList();
    final selectedId = recorder.recording
        ? recorder.vehicleId
        : (choices.any((v) => v.id == _vehicleId) ? _vehicleId : choices.firstOrNull?.id);
    final busy = recorder.starting;

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        if (device.disabled)
          const Padding(
            padding: EdgeInsets.only(bottom: 16),
            child: Message(
              'This phone is disabled in this organization, so uploads are refused. Enable it in Mapache on the web.',
              tone: Tone.warning,
            ),
          ),
        Panel(
          title: 'Vehicle',
          child: choices.isEmpty
              ? const Message('Link this phone to a vehicle on the This phone tab first.', tone: Tone.muted)
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    DropdownButtonFormField<String>(
                      initialValue: selectedId,
                      items: [for (final v in choices) DropdownMenuItem(value: v.id, child: Text(v.name))],
                      onChanged: recorder.recording || busy ? null : (id) => setState(() => _vehicleId = id),
                      decoration: const InputDecoration(),
                    ),
                    const SizedBox(height: 12),
                    recorder.recording
                        ? FilledButton.icon(
                            style: FilledButton.styleFrom(backgroundColor: Palette.critical),
                            onPressed: () => ref.read(recorderProvider.notifier).stop(),
                            icon: const Icon(Icons.stop),
                            label: const Text('Stop'),
                          )
                        : FilledButton.icon(
                            onPressed: busy || selectedId == null
                                ? null
                                : () => ref
                                      .read(recorderProvider.notifier)
                                      .start(deviceId: device.id, vehicleId: selectedId),
                            icon: const Icon(Icons.fiber_manual_record),
                            label: Text(busy ? 'Starting…' : 'Start recording'),
                          ),
                  ],
                ),
        ),
        if (recorder.error != null) ...[
          const SizedBox(height: 16),
          Message(
            recorder.error!,
            action: recorder.needsSettings
                ? OutlinedButton(onPressed: Geolocator.openAppSettings, child: const Text('Open Settings'))
                : null,
          ),
        ],
        const SizedBox(height: 16),
        _ReadoutsPanel(latest: recorder.latest),
        const SizedBox(height: 16),
        _UploadPanel(recorder: recorder),
        const SizedBox(height: 16),
        _ReportsPanel(reports: recorder.reports),
      ],
    );
  }
}

class _ReadoutsPanel extends StatelessWidget {
  const _ReadoutsPanel({required this.latest});

  final Map<String, Signal> latest;

  String _fmt(String name, int digits) => latest[name]?.value.toStringAsFixed(digits) ?? '—';

  @override
  Widget build(BuildContext context) {
    final speed = latest[GpsSignals.speed]?.value;
    final fix = latest[GpsSignals.latitude];
    final age = fix == null ? null : DateTime.now().difference(DateTime.fromMicrosecondsSinceEpoch(fix.ts));
    return Panel(
      title: 'GPS',
      trailing: Text(age == null ? 'no fix' : '${age.inSeconds}s ago', style: mono(size: 12, color: Palette.muted)),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text(
                speed == null ? '—' : (speed * 3.6).toStringAsFixed(1),
                style: mono(size: 44, weight: FontWeight.w700),
              ),
              const SizedBox(width: 8),
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Text('km/h', style: mono(color: Palette.muted)),
              ),
              const Spacer(),
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Text(
                  speed == null ? '' : '${speed.toStringAsFixed(2)} m/s',
                  style: mono(size: 12, color: Palette.muted),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          _Grid(
            cells: [
              ('Latitude', _fmt(GpsSignals.latitude, 6)),
              ('Longitude', _fmt(GpsSignals.longitude, 6)),
              ('Accuracy', latest[GpsSignals.accuracy] == null ? '—' : '±${_fmt(GpsSignals.accuracy, 1)} m'),
            ],
          ),
        ],
      ),
    );
  }
}

class _UploadPanel extends StatelessWidget {
  const _UploadPanel({required this.recorder});

  final RecorderState recorder;

  @override
  Widget build(BuildContext context) {
    final link = switch (recorder.link) {
      LinkState.connected => const StatusLabel(tone: Tone.good, label: 'Connected', icon: Icons.cloud_done_outlined),
      LinkState.connecting => const StatusLabel(
        tone: Tone.warning,
        label: 'Connecting',
        icon: Icons.cloud_sync_outlined,
      ),
      LinkState.reconnecting => const StatusLabel(
        tone: Tone.warning,
        label: 'Reconnecting',
        icon: Icons.cloud_sync_outlined,
      ),
      LinkState.refused => const StatusLabel(tone: Tone.critical, label: 'Refused', icon: Icons.cloud_off_outlined),
      LinkState.stopped || null => const StatusLabel(tone: Tone.muted, label: 'Idle', icon: Icons.cloud_outlined),
    };
    return Panel(
      title: 'Upload',
      trailing: link,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _Grid(
            cells: [
              ('Sent', '${recorder.sent}'),
              ('Queued', '${recorder.queued}'),
              if (recorder.dropped > 0) ('Dropped', '${recorder.dropped}'),
            ],
          ),
          if (recorder.linkError != null && recorder.link != LinkState.connected) ...[
            const SizedBox(height: 12),
            Message(recorder.linkError!, tone: recorder.link == LinkState.refused ? Tone.critical : Tone.warning),
          ],
        ],
      ),
    );
  }
}

class _ReportsPanel extends StatelessWidget {
  const _ReportsPanel({required this.reports});

  final List<IngestReport> reports;

  String _time(DateTime t) =>
      '${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}:${t.second.toString().padLeft(2, '0')}';

  @override
  Widget build(BuildContext context) => Panel(
    title: 'Errors from ingest',
    trailing: Text('${reports.length}', style: mono(size: 12, color: Palette.muted)),
    child: reports.isEmpty
        ? Text('None so far.', style: TextStyle(color: Palette.muted, fontSize: 13))
        : Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final r in reports)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Text(_time(r.at.toLocal()), style: mono(size: 12, color: Palette.muted)),
                          const SizedBox(width: 8),
                          Expanded(child: Text(r.message, style: const TextStyle(fontSize: 13))),
                        ],
                      ),
                      if (r.retryAfter != null)
                        Text(
                          'Resending after ${r.retryAfter!.inMilliseconds} ms',
                          style: mono(size: 12, color: Palette.muted),
                        ),
                      for (final e in r.rowErrors.take(3)) Text(e, style: mono(size: 12, color: Palette.muted)),
                    ],
                  ),
                ),
            ],
          ),
  );
}

class _Grid extends StatelessWidget {
  const _Grid({required this.cells});

  final List<(String, String)> cells;

  @override
  Widget build(BuildContext context) => ClipRRect(
    borderRadius: BorderRadius.circular(10),
    child: Container(
      color: Palette.border,
      child: Row(
        children: [
          for (final (i, (label, value)) in cells.indexed) ...[
            if (i > 0) const SizedBox(width: 1),
            Expanded(
              child: Container(
                color: Palette.panelRaised,
                padding: const EdgeInsets.all(10),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(label, style: TextStyle(color: Palette.muted, fontSize: 12)),
                    const SizedBox(height: 4),
                    FittedBox(
                      fit: BoxFit.scaleDown,
                      child: Text(value, style: mono(size: 15)),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    ),
  );
}

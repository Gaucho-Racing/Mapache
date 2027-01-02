import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../providers.dart';
import 'obd_plan.dart';

/// Whether recordings also read the car through an OBD board.
class ObdEnabled extends AsyncNotifier<bool> {
  static const storageKey = 'mapache.obd';

  @override
  Future<bool> build() async => await ref.read(storeProvider).read(storageKey) == 'on';

  Future<void> set(bool enabled) async {
    state = AsyncData(enabled);
    await ref.read(storeProvider).write(storageKey, enabled ? 'on' : 'off');
  }
}

final obdEnabledProvider = AsyncNotifierProvider<ObdEnabled, bool>(ObdEnabled.new);

typedef ObdVehicle = ({String orgId, String vehicleId});

final obdPlanProvider = FutureProvider.autoDispose.family<ObdPlan, ObdVehicle>(
  (ref, v) => ref.watch(apiProvider).obdPlan(v.orgId, v.vehicleId),
);

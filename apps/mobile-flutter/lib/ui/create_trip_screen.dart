import 'package:flutter/material.dart';

import '../app_scope.dart';
import '../core/format.dart';
import '../core/theme.dart';
import 'widgets/common.dart';

/// Plan a trip by hand (ported from sabai_app features/trips/create_trip_screen.dart).
/// Pops with the created SavedTrip.
class CreateTripScreen extends StatefulWidget {
  const CreateTripScreen({super.key});
  @override
  State<CreateTripScreen> createState() => _CreateTripScreenState();
}

class _CreateTripScreenState extends State<CreateTripScreen> {
  static const maxDays = 60; // services/api-go maxManualTripDays
  final _form = GlobalKey<FormState>();
  final _name = TextEditingController();
  final _dest = TextEditingController();
  final _budget = TextEditingController();
  DateTime? _start;
  int _days = 3, _travelers = 1;
  bool _busy = false;

  @override
  void dispose() {
    _name.dispose();
    _dest.dispose();
    _budget.dispose();
    super.dispose();
  }

  Future<void> _pickStart() async {
    final now = DateTime.now();
    final d = await showDatePicker(
      context: context,
      initialDate: _start ?? now,
      firstDate: DateTime(now.year - 1),
      lastDate: DateTime(now.year + 5),
    );
    if (d != null && mounted) setState(() => _start = d);
  }

  Future<void> _save() async {
    if (!(_form.currentState?.validate() ?? false)) return;
    final api = AppScope.apiOf(context);
    final nav = Navigator.of(context);
    setState(() => _busy = true);
    final t = await guarded(
      context,
      () => api.saveTrip(
        source: 'manual',
        name: _name.text.trim(),
        destination: _dest.text.trim(),
        startDate: _start == null ? '' : isoDate(_start!),
        days: _days,
        travelers: _travelers,
        budget: double.tryParse(_budget.text.trim()) ?? 0,
      ),
    );
    if (!mounted) return;
    setState(() => _busy = false);
    if (t != null) nav.pop(t);
  }

  Widget _stepper(String label, int value, int min, int max, void Function(int) set, String key) {
    return Row(children: [
      Expanded(child: Text(label, style: const TextStyle(fontWeight: FontWeight.w600))),
      IconButton(
        key: Key('$key-minus'),
        onPressed: value > min ? () => setState(() => set(value - 1)) : null,
        icon: const Icon(Icons.remove_circle_outline_rounded),
      ),
      SizedBox(width: 32, child: Text('$value', key: Key(key), textAlign: TextAlign.center, style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 16))),
      IconButton(
        key: Key('$key-plus'),
        onPressed: value < max ? () => setState(() => set(value + 1)) : null,
        icon: const Icon(Icons.add_circle_outline_rounded),
      ),
    ]);
  }

  @override
  Widget build(BuildContext context) {
    final end = _start?.add(Duration(days: _days - 1));
    return Scaffold(
      appBar: AppBar(title: const Text('สร้างทริปเอง')),
      body: Form(
        key: _form,
        child: ListView(padding: const EdgeInsets.all(16), children: [
          TepCard(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              TextFormField(
                key: const Key('ct-name'),
                controller: _name,
                maxLength: 120,
                decoration: const InputDecoration(labelText: 'ชื่อทริป (ไม่บังคับ)', prefixIcon: Icon(Icons.edit_outlined)),
              ),
              const SizedBox(height: 8),
              TextFormField(
                key: const Key('ct-destination'),
                controller: _dest,
                maxLength: 120,
                decoration: const InputDecoration(labelText: 'จุดหมาย', prefixIcon: Icon(Icons.place_outlined)),
                validator: (v) => (v ?? '').trim().isEmpty ? 'กรุณาระบุจุดหมาย' : null,
              ),
              const SizedBox(height: 4),
              ListTile(
                key: const Key('ct-start'),
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.event_rounded, color: TepColors.primary),
                title: Text(_start == null ? 'วันเริ่มเดินทาง (ไม่บังคับ)' : 'เริ่ม ${dmy(_start!)}'),
                subtitle: end == null ? null : Text('ถึง ${dmy(end)}'),
                trailing: _start == null
                    ? const Icon(Icons.chevron_right_rounded)
                    : IconButton(key: const Key('ct-start-clear'), tooltip: 'ล้างวันที่', icon: const Icon(Icons.close_rounded), onPressed: () => setState(() => _start = null)),
                onTap: _pickStart,
              ),
              _stepper('จำนวนวัน', _days, 1, maxDays, (v) => _days = v, 'ct-days'),
              const Text('ทริปยาวได้ไม่เกิน $maxDays วัน', style: TextStyle(color: TepColors.muted, fontSize: 12)),
              const SizedBox(height: 4),
              _stepper('ผู้เดินทาง', _travelers, 1, 10, (v) => _travelers = v, 'ct-travelers'),
              const SizedBox(height: 8),
              TextFormField(
                key: const Key('ct-budget'),
                controller: _budget,
                keyboardType: TextInputType.number,
                decoration: const InputDecoration(labelText: 'งบประมาณ (บาท, ไม่บังคับ)', prefixIcon: Icon(Icons.payments_outlined)),
                validator: (v) {
                  final t = (v ?? '').trim();
                  if (t.isEmpty) return null;
                  final n = double.tryParse(t);
                  return (n == null || n < 0) ? 'กรุณาใส่ตัวเลขที่ไม่ติดลบ' : null;
                },
              ),
            ]),
          ),
          const SizedBox(height: 16),
          FilledButton.icon(
            key: const Key('ct-save'),
            onPressed: _busy ? null : _save,
            icon: _busy
                ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white))
                : const Icon(Icons.check_rounded),
            label: const Text('สร้างทริป'),
          ),
        ]),
      ),
    );
  }
}

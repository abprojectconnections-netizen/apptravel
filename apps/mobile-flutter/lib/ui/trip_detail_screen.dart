import 'package:flutter/material.dart';

import '../app_scope.dart';
import '../core/format.dart';
import '../core/map_links.dart';
import '../core/theme.dart';
import '../data/models_engage.dart';
import 'widgets/common.dart';

/// Trip detail with editing (ported from sabai_app features/trips/trip_detail_screen.dart): days with dates,
/// Google Maps per activity and per day, add activity, delete trip. Pops `true` after a delete.
class TripDetailScreen extends StatefulWidget {
  const TripDetailScreen({super.key, required this.trip});
  final SavedTrip trip;
  @override
  State<TripDetailScreen> createState() => _TripDetailScreenState();
}

class _TripDetailScreenState extends State<TripDetailScreen> {
  late SavedTrip _trip = widget.trip;

  String _where(ItineraryItem it) => '${it.place.isNotEmpty ? it.place : it.text} ${_trip.destination}'.trim();

  Future<void> _openRoute(ItineraryDay d) async {
    final stops = d.items.map(_where).toList();
    final uri = mapsRouteUri(stops);
    if (uri == null) return;
    if (stops.length > maxMapWaypoints + 1) {
      ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Google Maps รองรับสูงสุด 10 จุดต่อเส้นทาง จึงแสดง 10 จุดแรก')));
    }
    await openExternal(context, uri);
  }

  Future<void> _addActivity() async {
    final draft = await showDialog<_ActivityDraft>(context: context, builder: (_) => _AddActivityDialog(trip: _trip));
    if (draft == null || !mounted) return;
    final api = AppScope.apiOf(context);
    final t = await guarded(
      context,
      () => api.addTripItem(_trip.id, day: draft.day, text: draft.text, place: draft.place, time: draft.time, endTime: draft.endTime),
    );
    if (t != null && mounted) {
      setState(() => _trip = t);
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('เพิ่มกิจกรรมแล้ว')));
    }
  }

  Future<void> _delete() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('ลบทริปนี้?'),
        content: const Text('กิจกรรมทั้งหมดในทริปจะถูกลบไปด้วย และกู้คืนไม่ได้'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('ยกเลิก')),
          FilledButton(
            key: const Key('confirm-delete-trip'),
            style: FilledButton.styleFrom(backgroundColor: TepColors.danger),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('ลบทริป'),
          ),
        ],
      ),
    );
    if (ok != true || !mounted) return;
    final api = AppScope.apiOf(context);
    final nav = Navigator.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final done = await guarded(context, () async {
      await api.deleteTrip(_trip.id);
      return true;
    });
    if (done == true) {
      messenger.showSnackBar(const SnackBar(content: Text('ลบทริปแล้ว')));
      nav.pop(true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = _trip;
    final days = t.itinerary?.days ?? const <ItineraryDay>[];
    final start = t.start;
    final end = t.dateOfDay(t.days);
    return Scaffold(
      appBar: AppBar(
        title: Text(t.displayName, maxLines: 1, overflow: TextOverflow.ellipsis),
        actions: [
          IconButton(key: const Key('delete-trip'), tooltip: 'ลบทริป', icon: const Icon(Icons.delete_outline_rounded), onPressed: _delete),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        key: const Key('add-activity'),
        onPressed: _addActivity,
        icon: const Icon(Icons.add_rounded),
        label: const Text('เพิ่มกิจกรรม'),
      ),
      body: ListView(padding: const EdgeInsets.fromLTRB(16, 16, 16, 96), children: [
        TepCard(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            if (t.name.trim().isNotEmpty)
              Row(children: [
                const Icon(Icons.place_outlined, size: 16, color: TepColors.primary),
                const SizedBox(width: 4),
                Expanded(child: Text(t.destination, style: const TextStyle(fontWeight: FontWeight.w700))),
              ]),
            if (start != null)
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text('${dmy(start)} – ${dmy(end!)}', key: const Key('trip-dates'), style: const TextStyle(color: TepColors.ink)),
              ),
            const SizedBox(height: 4),
            Text('${t.days} วัน · ${t.travelers} คน · งบ ${thb(t.budget)}', style: const TextStyle(color: TepColors.muted)),
          ]),
        ),
        const SizedBox(height: 12),
        if (days.isEmpty)
          const EmptyState(Icons.map_outlined, 'ยังไม่มีกิจกรรม\nกด "เพิ่มกิจกรรม" เพื่อเริ่มวางแผน')
        else
          for (final d in days) _dayCard(d),
        if ((t.itinerary?.budget ?? const []).isNotEmpty)
          TepCard(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Text('สรุปงบประมาณ', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 15)),
              const SizedBox(height: 8),
              for (final b in t.itinerary!.budget)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 2),
                  child: Row(children: [Expanded(child: Text(b.label)), Text(thb(b.value), style: const TextStyle(fontWeight: FontWeight.w700))]),
                ),
            ]),
          ),
      ]),
    );
  }

  Widget _dayCard(ItineraryDay d) {
    final date = d.day > 0 ? _trip.dateOfDay(d.day) : null;
    return Padding(
      key: Key('day-${d.day}'),
      padding: const EdgeInsets.only(bottom: 10),
      child: TepCard(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(d.title, style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 15)),
                if (date != null) Text(dmy(date), style: const TextStyle(color: TepColors.muted, fontSize: 12)),
              ]),
            ),
            if (d.items.isNotEmpty)
              TextButton.icon(
                key: Key('route-day-${d.day}'),
                onPressed: () => _openRoute(d),
                icon: const Icon(Icons.route_rounded, size: 18),
                label: const Text('ดูเส้นทางทั้งวัน'),
              ),
          ]),
          const SizedBox(height: 6),
          for (var i = 0; i < d.items.length; i++)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                SizedBox(
                  width: 92,
                  child: Text(
                    d.items[i].endTime.isEmpty ? d.items[i].time : '${d.items[i].time}–${d.items[i].endTime}',
                    style: const TextStyle(color: TepColors.primary, fontWeight: FontWeight.w700),
                  ),
                ),
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(d.items[i].text),
                    if (d.items[i].place.isNotEmpty) Text(d.items[i].place, style: const TextStyle(color: TepColors.muted, fontSize: 12)),
                  ]),
                ),
                IconButton(
                  key: Key('map-${d.day}-$i'),
                  tooltip: 'เปิดแผนที่',
                  visualDensity: VisualDensity.compact,
                  icon: const Icon(Icons.map_outlined, color: TepColors.primary),
                  onPressed: () => openExternal(context, mapsSearchUri(_where(d.items[i]))),
                ),
              ]),
            ),
        ]),
      ),
    );
  }
}

class _ActivityDraft {
  const _ActivityDraft(this.day, this.text, this.place, this.time, this.endTime);
  final int day;
  final String text, place, time, endTime;
}

class _AddActivityDialog extends StatefulWidget {
  const _AddActivityDialog({required this.trip});
  final SavedTrip trip;
  @override
  State<_AddActivityDialog> createState() => _AddActivityDialogState();
}

class _AddActivityDialogState extends State<_AddActivityDialog> {
  final _text = TextEditingController();
  final _place = TextEditingController();
  int _day = 1;
  TimeOfDay? _start, _end;
  String? _problem;

  @override
  void dispose() {
    _text.dispose();
    _place.dispose();
    super.dispose();
  }

  String _hhmm(TimeOfDay? t) => t == null ? '' : '${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}';

  String _dayLabel(int d) {
    final date = widget.trip.dateOfDay(d);
    return date == null ? 'วันที่ $d' : 'วันที่ $d · ${dmy(date)}';
  }

  void _submit() {
    final text = _text.text.trim();
    final s = _hhmm(_start), e = _hhmm(_end);
    String? problem;
    if (text.isEmpty) {
      problem = 'กรุณาระบุชื่อกิจกรรม';
    } else if (e.isNotEmpty && (s.isEmpty || e.compareTo(s) < 0)) {
      problem = 'เวลาสิ้นสุดต้องไม่ก่อนเวลาเริ่ม';
    }
    if (problem != null) {
      setState(() => _problem = problem);
      return;
    }
    Navigator.pop(context, _ActivityDraft(_day, text, _place.text.trim(), s, e));
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('เพิ่มกิจกรรม'),
      content: SingleChildScrollView(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          DropdownButtonFormField<int>(
            key: const Key('activity-day'),
            initialValue: _day,
            isExpanded: true,
            decoration: const InputDecoration(labelText: 'วัน'),
            items: [for (var d = 1; d <= widget.trip.days; d++) DropdownMenuItem(value: d, child: Text(_dayLabel(d)))],
            onChanged: (v) => setState(() => _day = v ?? 1),
          ),
          const SizedBox(height: 8),
          TextField(
            key: const Key('activity-text'),
            controller: _text,
            maxLength: 200,
            decoration: const InputDecoration(labelText: 'ชื่อกิจกรรม'),
          ),
          TextField(
            key: const Key('activity-place'),
            controller: _place,
            maxLength: 190,
            decoration: const InputDecoration(labelText: 'สถานที่ (ไม่บังคับ ใช้เปิดแผนที่)'),
          ),
          ListTile(
            key: const Key('activity-start'),
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.schedule_rounded, color: TepColors.primary),
            title: Text(_start == null ? 'เวลาเริ่ม (ไม่บังคับ)' : _hhmm(_start)),
            onTap: () async {
              final p = await showTimePicker(context: context, initialTime: _start ?? const TimeOfDay(hour: 9, minute: 0));
              if (p != null) setState(() => _start = p);
            },
          ),
          ListTile(
            key: const Key('activity-end'),
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.schedule_outlined, color: TepColors.primary),
            title: Text(_end == null ? 'เวลาสิ้นสุด (ไม่บังคับ)' : _hhmm(_end)),
            onTap: () async {
              final p = await showTimePicker(context: context, initialTime: _end ?? _start ?? const TimeOfDay(hour: 10, minute: 0));
              if (p != null) setState(() => _end = p);
            },
          ),
          if (_problem != null) Text(_problem!, key: const Key('activity-problem'), style: const TextStyle(color: TepColors.danger)),
        ]),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('ยกเลิก')),
        FilledButton(key: const Key('save-activity'), onPressed: _submit, child: const Text('เพิ่ม')),
      ],
    );
  }
}

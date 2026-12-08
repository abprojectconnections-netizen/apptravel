import 'package:flutter/material.dart';

import '../app_scope.dart';
import '../core/flights.dart';
import '../core/theme.dart';
import '../data/models.dart';
import 'listing_detail_screen.dart';
import 'widgets/common.dart';

/// Flights (ported from sabai_app features/flights). Flights are ordinary catalogue listings of type "flight" and
/// book through the normal booking flow. They are simulated sandbox data: no real ticket, no real charge.
class FlightsScreen extends StatelessWidget {
  const FlightsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final api = AppScope.apiOf(context);
    return Scaffold(
      appBar: AppBar(title: const Text('เที่ยวบิน')),
      body: AsyncBody<ListingPage>(
        load: () => api.listings(type: 'flight', limit: 50), // API maximum; one page covers the sandbox catalogue
        builder: (context, page, reload) => _FlightsBody(all: page.items, reload: reload),
      ),
    );
  }
}

class _FlightsBody extends StatefulWidget {
  const _FlightsBody({required this.all, required this.reload});
  final List<ListingSummary> all;
  final Future<void> Function() reload;
  @override
  State<_FlightsBody> createState() => _FlightsBodyState();
}

class _FlightsBodyState extends State<_FlightsBody> {
  String? _from, _to;
  FlightSort _sort = FlightSort.cheapest;

  Widget _airportMenu(Key key, String label, String? value, List<String> airports, ValueChanged<String?> onChanged) {
    return DropdownButtonFormField<String?>(
      key: key,
      initialValue: value,
      isExpanded: true,
      decoration: InputDecoration(labelText: label, prefixIcon: const Icon(Icons.flight_takeoff_rounded)),
      items: [
        const DropdownMenuItem<String?>(value: null, child: Text('ทั้งหมด')),
        for (final a in airports) DropdownMenuItem<String?>(value: a, child: Text(a)),
      ],
      onChanged: onChanged,
    );
  }

  @override
  Widget build(BuildContext context) {
    final airports = flightAirports(widget.all);
    final flights = selectFlights(widget.all, from: _from, to: _to, sort: _sort);
    return RefreshIndicator(
      onRefresh: widget.reload,
      child: ListView(padding: const EdgeInsets.all(16), children: [
        Container(
          key: const Key('flights-sandbox-notice'),
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: TepColors.primaryLight,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: TepColors.secondary),
          ),
          child: const Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Icon(Icons.science_outlined, color: TepColors.primary),
            SizedBox(width: 8),
            Expanded(
              child: Text('ระบบทดสอบ (SANDBOX): เที่ยวบินเป็นข้อมูลจำลอง ไม่ใช่ตั๋วจริง และการชำระเงินเป็นการจำลอง ไม่มีการตัดเงินจริง',
                  style: TextStyle(color: TepColors.ink)),
            ),
          ]),
        ),
        const SizedBox(height: 12),
        TepCard(
          child: Column(children: [
            Row(children: [
              Expanded(child: _airportMenu(const Key('flight-from'), 'ต้นทาง', _from, airports, (v) => setState(() => _from = v))),
              const SizedBox(width: 8),
              Expanded(child: _airportMenu(const Key('flight-to'), 'ปลายทาง', _to, airports, (v) => setState(() => _to = v))),
            ]),
            const SizedBox(height: 8),
            Align(
              alignment: Alignment.centerLeft,
              child: Wrap(spacing: 8, children: [
                ChoiceChip(
                  key: const Key('flight-sort-cheapest'),
                  label: const Text('ราคาถูกสุด'),
                  selected: _sort == FlightSort.cheapest,
                  onSelected: (_) => setState(() => _sort = FlightSort.cheapest),
                ),
                ChoiceChip(
                  key: const Key('flight-sort-rating'),
                  label: const Text('คะแนนสูงสุด'),
                  selected: _sort == FlightSort.topRated,
                  onSelected: (_) => setState(() => _sort = FlightSort.topRated),
                ),
              ]),
            ),
          ]),
        ),
        const SizedBox(height: 12),
        if (flights.isEmpty)
          const EmptyState(Icons.flight_rounded, 'ไม่พบเที่ยวบินตามเงื่อนไข', key: Key('flights-empty'))
        else
          for (final f in flights)
            Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: ListingTile(
                f,
                key: Key('flight-${f.id}'),
                onTap: () => Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => ListingDetailScreen(listingId: f.id))),
              ),
            ),
      ]),
    );
  }
}

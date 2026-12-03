import '../data/models.dart';

/// Airport route read from a flight listing's name, e.g. "BKK → HKT บินตรง".
///
/// Ported from sabai_app (domain/flight_info.dart). The catalogue has no structured flight fields yet, so this is
/// a display-only parse: a flight whose name does not match still shows and books like any listing.
class FlightRoute {
  const FlightRoute(this.from, this.to);
  final String from, to;

  static final RegExp _pattern = RegExp(r'\b([A-Z]{3})\s*(?:→|->)\s*([A-Z]{3})\b');

  static FlightRoute? tryParse(ListingSummary l) {
    if (l.type != 'flight') return null;
    final m = _pattern.firstMatch(l.name);
    return m == null ? null : FlightRoute(m.group(1)!, m.group(2)!);
  }
}

/// The API has no departure time, so "earliest" from sabai_app is replaced by rating, which the data does carry.
enum FlightSort { cheapest, topRated }

/// Flights only, filtered by optional airport codes, then sorted. Flights without a parsable route stay in the list
/// when no airport filter is set (nothing bookable silently disappears) and drop out when one is.
List<ListingSummary> selectFlights(List<ListingSummary> all, {String? from, String? to, FlightSort sort = FlightSort.cheapest}) {
  final out = all.where((l) {
    if (l.type != 'flight') return false;
    final r = FlightRoute.tryParse(l);
    if (from != null && r?.from != from) return false;
    if (to != null && r?.to != to) return false;
    return true;
  }).toList();
  out.sort((a, b) {
    final c = sort == FlightSort.cheapest ? a.priceFrom.compareTo(b.priceFrom) : b.rating.compareTo(a.rating);
    return c != 0 ? c : a.name.compareTo(b.name);
  });
  return out;
}

/// Sorted airport codes present in [all], for the origin/destination menus.
List<String> flightAirports(List<ListingSummary> all) {
  final s = <String>{};
  for (final l in all) {
    final r = FlightRoute.tryParse(l);
    if (r != null) s.addAll([r.from, r.to]);
  }
  return s.toList()..sort();
}

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tep_mobile/core/flights.dart';
import 'package:tep_mobile/core/map_links.dart';
import 'package:tep_mobile/data/mock_api_client.dart';
import 'package:tep_mobile/data/models.dart';
import 'package:tep_mobile/main.dart';

ListingSummary _l(int id, String type, String name, {double price = 1000, double rating = 4}) => ListingSummary(
    id: id, type: type, name: name, location: '', rating: rating, reviewCount: 0, priceFrom: price);

void main() {
  group('flights logic', () {
    final all = [
      _l(1, 'flight', 'BKK → HKT บินตรง', price: 1890, rating: 4.4),
      _l(2, 'flight', 'BKK -> CNX', price: 1450, rating: 4.5),
      _l(3, 'flight', 'DMK → KBV บินตรง', price: 1290, rating: 4.3),
      _l(4, 'flight', 'เที่ยวบินพิเศษ', price: 999, rating: 3.0), // no parsable route
      _l(5, 'hotel', 'BKK → HKT hotel', price: 10),
    ];

    test('parses routes from flight names only', () {
      expect(FlightRoute.tryParse(all[0])!.from, 'BKK');
      expect(FlightRoute.tryParse(all[1])!.to, 'CNX');
      expect(FlightRoute.tryParse(all[3]), isNull);
      expect(FlightRoute.tryParse(all[4]), isNull, reason: 'non-flight listing');
    });

    test('airports are unique and sorted', () {
      expect(flightAirports(all), ['BKK', 'CNX', 'DMK', 'HKT', 'KBV']);
    });

    test('cheapest first, unparsable kept without filter, hotels excluded', () {
      expect(selectFlights(all).map((l) => l.id), [4, 3, 2, 1]);
    });

    test('rating sort', () {
      expect(selectFlights(all, sort: FlightSort.topRated).map((l) => l.id), [2, 1, 3, 4]);
    });

    test('airport filters drop unparsable flights', () {
      expect(selectFlights(all, from: 'BKK').map((l) => l.id), [2, 1]);
      expect(selectFlights(all, from: 'BKK', to: 'HKT').map((l) => l.id), [1]);
      expect(selectFlights(all, to: 'XXX'), isEmpty);
    });
  });

  test('mock client enforces the API listing limit (1..50), as services/api-go does', () async {
    final api = MockApiClient(latency: Duration.zero, settleAfter: Duration.zero);
    await expectLater(api.listings(type: 'flight', limit: 100), throwsA(isA<ApiException>().having((e) => e.status, 'status', 422)));
    expect((await api.listings(type: 'flight', limit: 50)).items, isNotEmpty);
  });

  group('map links', () {
    test('search uri encodes the query', () {
      final u = mapsSearchUri(' หาดป่าตอง ภูเก็ต ');
      expect(u.host, 'www.google.com');
      expect(u.queryParameters['api'], '1');
      expect(u.queryParameters['query'], 'หาดป่าตอง ภูเก็ต');
    });

    test('route uri: last stop is destination, the rest waypoints, capped at 10 stops', () {
      expect(mapsRouteUri(['', '  ']), isNull);
      final one = mapsRouteUri(['A'])!;
      expect(one.queryParameters['destination'], 'A');
      expect(one.queryParameters.containsKey('waypoints'), isFalse);

      final many = mapsRouteUri([for (var i = 1; i <= 12; i++) 'P$i'])!;
      expect(many.queryParameters['destination'], 'P10');
      expect(many.queryParameters['waypoints']!.split('|'), [for (var i = 1; i <= 9; i++) 'P$i']);
      expect(many.queryParameters['travelmode'], 'driving');
    });
  });

  testWidgets('menu opens Flights; filter by origin and sort by rating', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(TepApp(api: MockApiClient(latency: Duration.zero, settleAfter: Duration.zero)));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('submit')));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('home-menu')));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byKey(const Key('menu-flights')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('menu-flights')));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('flights-sandbox-notice')), findsOneWidget);
    // Mock catalogue flights: 24 DMK→KBV ฿1290, 23 BKK→CNX ฿1450, 9 BKK→HKT ฿1890.
    double y(int id) => tester.getTopLeft(find.byKey(Key('flight-$id'))).dy;
    expect(y(24) < y(23) && y(23) < y(9), isTrue, reason: 'cheapest first');

    await tester.tap(find.byKey(const Key('flight-sort-rating')));
    await tester.pumpAndSettle();
    expect(y(23) < y(9) && y(9) < y(24), isTrue, reason: 'highest rating first');

    await tester.tap(find.byKey(const Key('flight-from')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('DMK').last);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('flight-24')), findsOneWidget);
    expect(find.byKey(const Key('flight-23')), findsNothing);
    expect(find.byKey(const Key('flight-9')), findsNothing);

    // The new screen is still orange.
    final bar = tester.widget<AppBar>(find.byType(AppBar).last);
    expect(Theme.of(tester.element(find.byType(AppBar).last)).appBarTheme.backgroundColor, const Color(0xFFC2410C));
    expect(bar.backgroundColor, isNull, reason: 'no per-screen colour override');
  });
}

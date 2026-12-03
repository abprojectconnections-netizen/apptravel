import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tep_mobile/data/mock_api_client.dart';
import 'package:tep_mobile/data/models.dart';
import 'package:tep_mobile/main.dart';

MockApiClient _fresh() => MockApiClient(latency: Duration.zero, settleAfter: Duration.zero);
Matcher _status(int s) => throwsA(isA<ApiException>().having((e) => e.status, 'status', s));

void main() {
  group('mock trips mirror services/api-go', () {
    test('manual trips: name, start date, 1..60 days; ai stays 1..14', () async {
      final api = _fresh();
      await api.login(MockApiClient.demoEmail, MockApiClient.demoPassword);
      final t = await api.saveTrip(source: 'manual', name: ' ทริปเหนือ ', destination: 'เชียงใหม่', startDate: '2027-01-10', days: 30, travelers: 2, budget: 0);
      expect(t.name, 'ทริปเหนือ');
      expect(t.displayName, 'ทริปเหนือ');
      expect(t.dateOfDay(3), DateTime(2027, 1, 12));
      await expectLater(api.saveTrip(source: 'manual', destination: 'x', days: 61, travelers: 1, budget: 0), _status(422));
      await expectLater(api.saveTrip(source: 'ai', destination: 'x', days: 15, travelers: 1, budget: 0), _status(422));
      await expectLater(api.saveTrip(source: 'manual', destination: 'x', days: 3, travelers: 1, budget: 0, startDate: '10/01/2027'), _status(422));
    });

    test('activities: validation, day created on first use, days kept in order', () async {
      final api = _fresh();
      await api.login(MockApiClient.demoEmail, MockApiClient.demoPassword);
      final t = await api.saveTrip(source: 'manual', destination: 'เชียงใหม่', days: 3, travelers: 1, budget: 0);
      await expectLater(api.addTripItem(t.id, day: 4, text: 'x'), _status(422));
      await expectLater(api.addTripItem(t.id, day: 1, text: '  '), _status(422));
      await expectLater(api.addTripItem(t.id, day: 1, text: 'x', endTime: '10:00'), _status(422));
      await expectLater(api.addTripItem(t.id, day: 1, text: 'x', time: '10:00', endTime: '09:00'), _status(422));
      await expectLater(api.addTripItem(999, day: 1, text: 'x'), _status(404));

      await api.addTripItem(t.id, day: 3, text: 'ดอยสุเทพ', place: 'วัดพระธาตุดอยสุเทพ', time: '08:00', endTime: '10:30');
      await api.addTripItem(t.id, day: 1, text: 'ถึงเชียงใหม่');
      final u = await api.addTripItem(t.id, day: 3, text: 'นิมมาน', time: '18:00');
      final days = u.itinerary!.days;
      expect(days.map((d) => d.day), [1, 3]);
      expect(days[1].title, 'วันที่ 3');
      expect(days[1].items.map((i) => i.text), ['ดอยสุเทพ', 'นิมมาน']);
      expect(days[1].items.first.endTime, '10:30');
      expect((await api.savedTrip(t.id)).itinerary!.days.length, 2);
    });

    test('delete removes the trip', () async {
      final api = _fresh();
      await api.login(MockApiClient.demoEmail, MockApiClient.demoPassword);
      final t = await api.saveTrip(source: 'manual', destination: 'ภูเก็ต', days: 2, travelers: 1, budget: 0);
      await api.deleteTrip(t.id);
      await expectLater(api.savedTrip(t.id), _status(404));
      await expectLater(api.deleteTrip(t.id), _status(404));
      expect(await api.savedTrips(), isEmpty);
    });
  });

  testWidgets('create a trip by hand, add an activity, then delete it — all in the orange theme', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(TepApp(api: _fresh()));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('submit')));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('home-menu')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('menu-trips')));
    await tester.pumpAndSettle();

    // Create.
    await tester.tap(find.byKey(const Key('create-trip')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('ct-save')));
    await tester.pumpAndSettle();
    expect(find.text('กรุณาระบุจุดหมาย'), findsOneWidget, reason: 'destination is required');
    await tester.enterText(find.byKey(const Key('ct-name')), 'ทริปเหนือหน้าหนาว');
    await tester.enterText(find.byKey(const Key('ct-destination')), 'เชียงใหม่');
    await tester.tap(find.byKey(const Key('ct-days-plus')));
    await tester.pump(); // rebuild between taps, as a real user's second tap would see the new value
    await tester.tap(find.byKey(const Key('ct-days-plus')));
    await tester.pump();
    expect(tester.widget<Text>(find.byKey(const Key('ct-days'))).data, '5');
    await tester.ensureVisible(find.byKey(const Key('ct-save')));
    await tester.tap(find.byKey(const Key('ct-save')));
    await tester.pumpAndSettle();

    // Lands on the new trip's detail page.
    expect(find.text('ทริปเหนือหน้าหนาว'), findsOneWidget);
    expect(find.textContaining('5 วัน'), findsOneWidget);
    expect(find.textContaining('ยังไม่มีกิจกรรม'), findsOneWidget);
    final appBarTheme = Theme.of(tester.element(find.byKey(const Key('delete-trip')))).appBarTheme;
    expect(appBarTheme.backgroundColor, const Color(0xFFC2410C));

    // Add an activity on day 1.
    await tester.tap(find.byKey(const Key('add-activity')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('save-activity')));
    await tester.pump();
    expect(find.byKey(const Key('activity-problem')), findsOneWidget);
    await tester.enterText(find.byKey(const Key('activity-text')), 'ไหว้พระดอยสุเทพ');
    await tester.enterText(find.byKey(const Key('activity-place')), 'วัดพระธาตุดอยสุเทพ');
    await tester.tap(find.byKey(const Key('save-activity')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('day-1')), findsOneWidget);
    expect(find.text('ไหว้พระดอยสุเทพ'), findsOneWidget);
    expect(find.byKey(const Key('route-day-1')), findsOneWidget);
    expect(find.byKey(const Key('map-1-0')), findsOneWidget);

    // Back to the list: the trip shows under its name.
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.text('ทริปเหนือหน้าหนาว'), findsOneWidget);

    // Delete it.
    await tester.tap(find.text('ทริปเหนือหน้าหนาว'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('delete-trip')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('confirm-delete-trip')));
    await tester.pumpAndSettle();
    expect(find.text('ทริปเหนือหน้าหนาว'), findsNothing);
    expect(find.textContaining('ยังไม่มีทริปที่บันทึก'), findsOneWidget);
  });
}

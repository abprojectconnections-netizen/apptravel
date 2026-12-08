// End-to-end: the real app (HttpApiClient) driving a running services/api-go, on a real desktop window.
//
// CI (job `e2e`): API in-memory with DEMO_DATASET=false, then
//   flutter create --platforms=linux .
//   xvfb-run -a flutter test integration_test -d linux --dart-define=E2E_API_URL=http://127.0.0.1:8080
// Locally (Windows): `flutter create --platforms=windows .` once, start the API, then
//   flutter test integration_test -d windows --dart-define=E2E_API_URL=http://127.0.0.1:8081
//
// Each test logs in as demo@tep.dev. The API keeps state between tests (one process), so the tests only assert what
// they created themselves or fixed seed data.

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:tep_mobile/data/http_api_client.dart';
import 'package:tep_mobile/main.dart';

const _apiUrl = String.fromEnvironment('E2E_API_URL');

/// Real network I/O does not schedule frames, so pumpAndSettle can return before a response arrives: pump until
/// [finder] matches or [timeout] passes.
Future<void> waitFor(WidgetTester tester, Finder finder, {Duration timeout = const Duration(seconds: 20)}) async {
  final end = DateTime.now().add(timeout);
  while (DateTime.now().isBefore(end)) {
    await tester.pump(const Duration(milliseconds: 100));
    if (finder.evaluate().isNotEmpty) {
      await tester.pumpAndSettle();
      return;
    }
  }
  throw TestFailure('timed out after $timeout waiting for $finder');
}

Future<void> tapAndWait(WidgetTester tester, Finder target, Finder next) async {
  await tester.ensureVisible(target);
  await tester.pumpAndSettle();
  await tester.tap(target);
  await waitFor(tester, next);
}

Future<void> boot(WidgetTester tester) async {
  // Phone-sized view: on a wide desktop window the app switches to its NavigationRail layout (TepBreakpoints),
  // and these flows are written for the phone layout the app ships on.
  tester.view.physicalSize = const Size(1080, 2400);
  tester.view.devicePixelRatio = 2.5;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(TepApp(api: HttpApiClient(baseUrl: _apiUrl), modeLabel: 'http'));
  await waitFor(tester, find.byKey(const Key('submit')));
  // Login form is prefilled with the dev demo account (demo@tep.dev / Passw0rd!).
  await tapAndWait(tester, find.byKey(const Key('submit')), find.byKey(const Key('home-menu')));
}

Future<void> openMenu(WidgetTester tester, String id) async {
  await tapAndWait(tester, find.byKey(const Key('home-menu')), find.byKey(Key('menu-$id')));
  await tester.ensureVisible(find.byKey(Key('menu-$id')));
  await tester.pumpAndSettle();
  await tester.tap(find.byKey(Key('menu-$id')));
  await tester.pumpAndSettle();
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() {
    if (_apiUrl.isEmpty) fail('pass --dart-define=E2E_API_URL=http://127.0.0.1:8080');
  });

  testWidgets('book an attraction and pay with Wallet; it shows in My Bookings', (tester) async {
    await boot(tester);
    await tapAndWait(tester, find.byKey(const Key('cat-attraction')), find.text('ดอยสุเทพ + ไนท์ซาฟารี'));
    await tapAndWait(tester, find.text('ดอยสุเทพ + ไนท์ซาฟารี').first, find.byKey(const Key('book-now')));
    await tapAndWait(tester, find.byKey(const Key('book-now')), find.byKey(const Key('to-payment')));
    await tapAndWait(tester, find.byKey(const Key('to-payment')), find.byKey(const Key('method-wallet')));
    expect(find.textContaining('TEP-'), findsWidgets, reason: 'booking reference from the API');
    await tapAndWait(tester, find.byKey(const Key('method-wallet')), find.byKey(const Key('pay')));
    await tapAndWait(tester, find.byKey(const Key('pay')), find.text('การจองสำเร็จ'));
    await tapAndWait(tester, find.byKey(const Key('done')), find.byType(NavigationBar));
    await tapAndWait(
      tester,
      find.descendant(of: find.byType(NavigationBar), matching: find.text('การจอง')),
      find.text('ดอยสุเทพ + ไนท์ซาฟารี'),
    );
    expect(find.text('ยืนยันแล้ว'), findsWidgets);
  });

  testWidgets('plan a trip by hand, add an activity, delete it (orange theme)', (tester) async {
    final name = 'E2E ${DateTime.now().millisecondsSinceEpoch}';
    await boot(tester);
    await openMenu(tester, 'trips');
    await waitFor(tester, find.byKey(const Key('create-trip')));
    await tapAndWait(tester, find.byKey(const Key('create-trip')), find.byKey(const Key('ct-destination')));
    await tester.enterText(find.byKey(const Key('ct-name')), name);
    await tester.enterText(find.byKey(const Key('ct-destination')), 'เชียงใหม่');
    await tester.tap(find.byKey(const Key('ct-days-plus')));
    await tester.pumpAndSettle();
    await tapAndWait(tester, find.byKey(const Key('ct-save')), find.byKey(const Key('add-activity')));

    expect(find.text(name), findsOneWidget, reason: 'detail page of the new trip');
    expect(find.textContaining('4 วัน'), findsOneWidget);
    final bar = Theme.of(tester.element(find.byKey(const Key('delete-trip')))).appBarTheme;
    expect(bar.backgroundColor, const Color(0xFFC2410C), reason: 'Sunset Journey orange');

    await tapAndWait(tester, find.byKey(const Key('add-activity')), find.byKey(const Key('activity-text')));
    await tester.enterText(find.byKey(const Key('activity-text')), 'ไหว้พระดอยสุเทพ');
    await tester.enterText(find.byKey(const Key('activity-place')), 'วัดพระธาตุดอยสุเทพ');
    await tapAndWait(tester, find.byKey(const Key('save-activity')), find.byKey(const Key('day-1')));
    expect(find.text('ไหว้พระดอยสุเทพ'), findsOneWidget);
    expect(find.byKey(const Key('route-day-1')), findsOneWidget);

    await tapAndWait(tester, find.byKey(const Key('delete-trip')), find.byKey(const Key('confirm-delete-trip')));
    await tapAndWait(tester, find.byKey(const Key('confirm-delete-trip')), find.byKey(const Key('create-trip')));
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
    expect(find.text(name), findsNothing, reason: 'deleted on the server, gone after reload');
  });

  testWidgets('flights: sandbox notice and only flight listings from the API', (tester) async {
    await boot(tester);
    await openMenu(tester, 'flights');
    await waitFor(tester, find.byKey(const Key('flights-sandbox-notice')));
    await waitFor(tester, find.byKey(const Key('flight-9')));
    expect(find.byKey(const Key('flight-23')), findsOneWidget);
    expect(find.byKey(const Key('flight-24')), findsOneWidget);
  });

  testWidgets('logout returns to the login screen', (tester) async {
    await boot(tester);
    await tapAndWait(
      tester,
      find.descendant(of: find.byType(NavigationBar), matching: find.text('โปรไฟล์')),
      find.byKey(const Key('logout')),
    );
    await tapAndWait(tester, find.byKey(const Key('logout')), find.byKey(const Key('submit')));
  });
}

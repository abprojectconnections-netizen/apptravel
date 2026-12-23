import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tep_mobile/core/theme.dart';
import 'package:tep_mobile/data/mock_api_client.dart';
import 'package:tep_mobile/main.dart';
import 'package:tep_mobile/ui/widgets/common.dart';

/// Guards the shared design system: one status-colour rule, one button scale, one menu layout for every shell.
void main() {
  test('status tones: success / danger / pending use the theme colours (pending is AA-readable warning, not yellow)', () {
    for (final s in ['confirmed', 'completed', 'approved', 'published', 'paid']) {
      expect(TepColors.tone(s), TepColors.success, reason: s);
    }
    for (final s in ['cancelled', 'rejected', 'suspended', 'failed']) {
      expect(TepColors.tone(s), TepColors.danger, reason: s);
    }
    for (final s in ['pending', 'open', 'awaiting_payment', 'something-new']) {
      expect(TepColors.tone(s), TepColors.warning, reason: s);
    }
  });

  test('placeholder gradients stay on the Sunset palette for any id', () {
    final allowed = TepColors.sunsetGradients.expand((g) => g).toSet();
    for (final id in [0, 1, 7, 42, -3, 999]) {
      expect(TepColors.sunset(id).colors.every(allowed.contains), isTrue, reason: 'id $id');
    }
  });

  testWidgets('StatusBadge and Pill render the same badge', (tester) async {
    await tester.pumpWidget(const MaterialApp(home: Column(children: [StatusBadge('pending'), Pill('x', color: TepColors.warning)])));
    final texts = tester.widgetList<Text>(find.byType(Text)).toList();
    expect(texts.first.style?.color, TepColors.warning);
    expect(texts.first.style?.fontSize, texts.last.style?.fontSize);
  });

  testWidgets('theme buttons share one shape; compact variant is 40 px and content-width', (tester) async {
    late BuildContext ctx;
    await tester.pumpWidget(MaterialApp(
      theme: TepTheme.light(),
      home: Builder(builder: (c) {
        ctx = c;
        return Center(
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            FilledButton(key: const Key('compact'), style: TepButtons.compact(TepButtons.danger), onPressed: () {}, child: const Text('ลบ')),
          ]),
        );
      }),
    ));
    final t = Theme.of(ctx);
    final filled = t.filledButtonTheme.style!.shape!.resolve({});
    final outlined = t.outlinedButtonTheme.style!.shape!.resolve({});
    expect(outlined, filled);
    // Visual height 40; the tap target stays 48 (Material's accessibility padding).
    final size = tester.getSize(find.descendant(of: find.byKey(const Key('compact')), matching: find.byType(Material)).first);
    expect(size.height, 40);
    expect(tester.getSize(find.byKey(const Key('compact'))).height, greaterThanOrEqualTo(48));
    expect(size.width, lessThan(200));
    final style = tester.widget<FilledButton>(find.byKey(const Key('compact'))).style!;
    expect(style.backgroundColor!.resolve({}), TepColors.danger);
  });

  testWidgets('portal on a wide screen uses the same rail layout as the traveler app', (tester) async {
    tester.view.physicalSize = const Size(1440, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(TepApp(api: MockApiClient(latency: Duration.zero), modeLabel: 'mock'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('email')), 'admin@tep.dev');
    await tester.tap(find.byKey(const Key('submit')));
    await tester.pumpAndSettle();
    expect(find.byType(NavigationRail), findsOneWidget);
    expect(find.byType(NavigationBar), findsNothing);
    expect(tester.widget(find.byKey(const Key('portal-nav'))), isA<NavigationRail>());
    await tester.tap(find.descendant(of: find.byKey(const Key('portal-nav')), matching: find.text('ผู้ใช้')));
    await tester.pumpAndSettle();
    expect(tester.widget<Text>(find.byKey(const Key('portal-title'))).data, 'แอดมิน · ผู้ใช้');
  });
}

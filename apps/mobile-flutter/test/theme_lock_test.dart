// Theme lock: the "Sunset Journey" orange brand is a product requirement.
//
// These tests fail if anyone changes the orange brand tokens or stops the app
// from using TepTheme (for example while porting screens from another app
// that ships its own theme). Changing a value here must be a deliberate,
// reviewed brand decision — update the expected value AND docs/ux in the same PR.

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tep_mobile/core/theme.dart';
import 'package:tep_mobile/data/mock_api_client.dart';
import 'package:tep_mobile/main.dart';

void main() {
  group('TepColors brand tokens (orange)', () {
    const expected = <String, Color>{
      'primary': Color(0xFFC2410C), // orange-700
      'primaryDeep': Color(0xFF9A3412), // orange-800
      'primaryLight': Color(0xFFFFF0E8),
      'secondary': Color(0xFFFB923C), // orange-400
      'coral': Color(0xFFE85D75),
      'highlight': Color(0xFFEAB308),
    };
    const actual = <String, Color>{
      'primary': TepColors.primary,
      'primaryDeep': TepColors.primaryDeep,
      'primaryLight': TepColors.primaryLight,
      'secondary': TepColors.secondary,
      'coral': TepColors.coral,
      'highlight': TepColors.highlight,
    };

    for (final name in expected.keys) {
      test('$name is unchanged', () {
        expect(actual[name], expected[name]);
      });
    }

    test('primary and secondary stay in the orange hue range', () {
      for (final c in [TepColors.primary, TepColors.primaryDeep, TepColors.secondary]) {
        final hue = HSVColor.fromColor(c).hue;
        expect(hue, inInclusiveRange(10, 40), reason: 'hue=$hue for $c');
      }
    });
  });

  group('TepTheme.light() wires the orange tokens', () {
    final theme = TepTheme.light();

    test('color scheme primary/secondary', () {
      expect(theme.colorScheme.primary, TepColors.primary);
      expect(theme.colorScheme.onPrimary, Colors.white);
      expect(theme.colorScheme.secondary, TepColors.secondary);
    });

    test('app bar is orange with white text', () {
      expect(theme.appBarTheme.backgroundColor, TepColors.primary);
      expect(theme.appBarTheme.foregroundColor, Colors.white);
    });

    test('filled buttons are orange', () {
      final style = theme.filledButtonTheme.style!;
      expect(style.backgroundColor!.resolve(<WidgetState>{}), TepColors.primary);
      expect(style.foregroundColor!.resolve(<WidgetState>{}), Colors.white);
    });

    test('navigation indicator uses the secondary orange', () {
      expect(theme.navigationBarTheme.indicatorColor,
          TepColors.secondary.withValues(alpha: 0.30));
    });
  });

  testWidgets('TepApp actually uses TepTheme (not another app theme)',
      (tester) async {
    await tester.pumpWidget(
        TepApp(api: MockApiClient(latency: Duration.zero), modeLabel: 'mock'));
    await tester.pumpAndSettle();

    final app = tester.widget<MaterialApp>(find.byType(MaterialApp));
    expect(app.theme?.colorScheme.primary, TepColors.primary);
    expect(app.theme?.appBarTheme.backgroundColor, TepColors.primary);
  });
}

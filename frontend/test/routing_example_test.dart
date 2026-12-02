import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:vetka_routing_example/domain/routing.dart';
import 'package:vetka_routing_example/main.dart';

void main() {
  testWidgets('Each mode resolves selected and unselected domains', (
    tester,
  ) async {
    await tester.pumpWidget(const MaterialApp(home: RoutingExample()));
    for (final (mode, selected, other) in [
      (RoutingMode.allTraffic, 'Через VPN', 'Через VPN'),
      (RoutingMode.selectedProxy, 'Через VPN', 'Напрямую'),
      (RoutingMode.selectedDirect, 'Напрямую', 'Через VPN'),
    ]) {
      await tester.tap(find.text(mode.label));
      await tester.pumpAndSettle();
      expect(find.widgetWithText(ListTile, 'example.org'), findsOneWidget);
      expect(
        find.descendant(
          of: find.widgetWithText(ListTile, 'example.org'),
          matching: find.text(selected),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(
          of: find.widgetWithText(ListTile, 'example.net'),
          matching: find.text(other),
        ),
        findsOneWidget,
      );
    }
  });
}

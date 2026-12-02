import 'package:flutter/material.dart';

import 'domain/routing.dart';
import 'ui/routing_mode_selector.dart';

void main() => runApp(const MaterialApp(home: RoutingExample()));

class RoutingExample extends StatefulWidget {
  const RoutingExample({super.key});

  @override
  State<RoutingExample> createState() => _RoutingExampleState();
}

class _RoutingExampleState extends State<RoutingExample> {
  static const service = ServiceEntry('example', 'Example', '', [
    'example.org',
  ]);
  RoutingMode mode = RoutingMode.selectedProxy;

  @override
  Widget build(BuildContext context) {
    final plan = RoutingPlan([service], mode: mode);
    return Scaffold(
      appBar: AppBar(title: const Text('Маршрутизация')),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            RoutingModeSelector(
              mode: mode,
              onChanged: (value) => setState(() => mode = value),
            ),
            for (final host in ['example.org', 'example.net'])
              ListTile(
                title: Text(host),
                trailing: Text(switch (plan.resolve(host)) {
                  RouteTarget.proxy => 'Через VPN',
                  RouteTarget.direct => 'Напрямую',
                  RouteTarget.block => 'Заблокировано',
                }),
              ),
          ],
        ),
      ),
    );
  }
}

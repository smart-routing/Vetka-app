import 'package:flutter/material.dart';

import '../domain/routing.dart';
import 'vetka_theme.dart';

class RoutingModeSelector extends StatelessWidget {
  const RoutingModeSelector({
    super.key,
    required this.mode,
    required this.onChanged,
  });
  final RoutingMode mode;
  final ValueChanged<RoutingMode>? onChanged;
  @override
  Widget build(BuildContext context) => Column(
    children: [
      for (final option in RoutingMode.values)
        Padding(
          padding: const EdgeInsets.only(bottom: 6),
          child: Semantics(
            selected: mode == option,
            button: true,
            child: InkWell(
              onTap: onChanged == null ? null : () => onChanged!(option),
              borderRadius: BorderRadius.circular(14),
              child: AnimatedContainer(
                duration: VetkaTokens.duration(context),
                constraints: const BoxConstraints(minHeight: 48),
                padding: const EdgeInsets.symmetric(
                  horizontal: 12,
                  vertical: 10,
                ),
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(14),
                  color: mode == option
                      ? VetkaPalette.of(context).accentBg
                      : Colors.transparent,
                  border: Border.all(
                    color: mode == option
                        ? VetkaPalette.of(context).accent.withValues(alpha: .4)
                        : Colors.transparent,
                  ),
                ),
                child: Row(
                  children: [
                    Icon(
                      mode == option
                          ? Icons.radio_button_checked
                          : Icons.radio_button_off,
                      size: 18,
                      color: mode == option
                          ? VetkaPalette.of(context).accent
                          : VetkaPalette.of(context).textSecondary,
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        option.label,
                        style: TextStyle(
                          fontSize: 14,
                          color: mode == option
                              ? VetkaPalette.of(context).textPrimary
                              : VetkaPalette.of(context).textSecondary,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
    ],
  );
}

import 'dart:convert';
import 'dart:io';
import 'routing.dart';

enum RoutingRuleType {
  domainExact,
  domainSuffix,
  ip,
  cidr,
  domainRuleset,
  ipRuleset,
}

enum RoutingRuleAction { proxy, direct, block }

/// Inline rulesets only; imported routing data cannot cause an arbitrary download.
class UserRoutingRule {
  factory UserRoutingRule({
    required String id,
    required String name,
    required RoutingRuleType type,
    required Iterable<String> values,
    required RoutingRuleAction action,
    int priority = 100,
    bool enabled = true,
    bool exception = false,
  }) {
    if (!RegExp(r'^[a-zA-Z0-9:_-]{1,80}$').hasMatch(id) ||
        name.trim().isEmpty ||
        name.length > 80 ||
        priority < 0 ||
        priority > 1000) {
      throw const FormatException(
        'Проверьте название и приоритет правила (0–1000).',
      );
    }
    final normalized =
        values.map((value) => normalize(type, value)).toSet().toList()..sort();
    if (normalized.isEmpty ||
        normalized.length > 64 ||
        (type != RoutingRuleType.domainRuleset &&
            type != RoutingRuleType.ipRuleset &&
            normalized.length != 1)) {
      throw const FormatException(
        'Одно значение для правила или до 64 значений для набора.',
      );
    }
    return UserRoutingRule._(
      id,
      name.trim(),
      type,
      List.unmodifiable(normalized),
      action,
      priority,
      enabled,
      exception,
    );
  }
  const UserRoutingRule._(
    this.id,
    this.name,
    this.type,
    this.values,
    this.action,
    this.priority,
    this.enabled,
    this.exception,
  );
  final String id, name;
  final RoutingRuleType type;
  final List<String> values;
  final RoutingRuleAction action;
  final int priority;
  final bool enabled, exception;
  bool get domain => [
    RoutingRuleType.domainExact,
    RoutingRuleType.domainSuffix,
    RoutingRuleType.domainRuleset,
  ].contains(type);
  static String normalize(RoutingRuleType type, String input) {
    final value = input.trim();
    if ([
      RoutingRuleType.domainExact,
      RoutingRuleType.domainSuffix,
      RoutingRuleType.domainRuleset,
    ].contains(type)) {
      return canonicalDomain(
        type == RoutingRuleType.domainExact
            ? value
            : value.replaceFirst(RegExp(r'^\*\.'), ''),
      );
    }
    final parts = value.split('/');
    final ip = InternetAddress.tryParse(parts.first);
    if (ip == null ||
        parts.length > 2 ||
        (type == RoutingRuleType.ip &&
            parts.length == 2 &&
            parts.last !=
                '${ip.type == InternetAddressType.IPv4 ? 32 : 128}') ||
        (type == RoutingRuleType.cidr && parts.length != 2)) {
      throw const FormatException('Введите корректный IP или CIDR.');
    }
    final max = ip.type == InternetAddressType.IPv4 ? 32 : 128;
    final prefix = parts.length == 1 ? max : int.tryParse(parts.last);
    if (prefix == null || prefix < 0 || prefix > max) {
      throw const FormatException('Некорректная маска CIDR.');
    }
    return '${ip.address}/$prefix';
  }

  bool matches(String input) {
    if (!enabled) return false;
    try {
      if (domain) {
        final host = canonicalDomain(input);
        return values.any(
          (value) =>
              host == value ||
              (type != RoutingRuleType.domainExact && host.endsWith('.$value')),
        );
      }
      return values.any((value) => matchesCidr(input, value));
    } catch (_) {
      return false;
    }
  }

  static bool matchesCidr(String input, String cidr) {
    final address = InternetAddress.tryParse(input);
    final parts = cidr.split('/');
    final network = InternetAddress.tryParse(parts.first);
    final prefix = parts.length == 2 ? int.tryParse(parts.last) : null;
    if (address == null ||
        network == null ||
        prefix == null ||
        address.type != network.type) {
      return false;
    }
    final left = address.rawAddress, right = network.rawAddress;
    if (prefix < 0 || prefix > left.length * 8) return false;
    for (var bit = 0; bit < prefix; bit++) {
      final mask = 1 << (7 - bit % 8);
      if ((left[bit ~/ 8] & mask) != (right[bit ~/ 8] & mask)) return false;
    }
    return true;
  }

  Map<String, Object> get match => {
    domain
            ? type == RoutingRuleType.domainExact
                  ? 'domain'
                  : 'domain_suffix'
            : 'ip_cidr':
        values,
  };
  Map<String, Object> get route => {
    ...match,
    'action': action == RoutingRuleAction.block ? 'reject' : 'route',
    if (action != RoutingRuleAction.block) 'outbound': action.name,
  };
  Map<String, Object> toJson() => {
    'id': id,
    'name': name,
    'type': type.name,
    'values': values,
    'action': action.name,
    'priority': priority,
    'enabled': enabled,
    'exception': exception,
  };
  factory UserRoutingRule.fromJson(Map value) => UserRoutingRule(
    id: value['id'] as String,
    name: value['name'] as String,
    type: RoutingRuleType.values.byName(value['type'] as String),
    values: (value['values'] as List).cast<String>(),
    action: RoutingRuleAction.values.byName(value['action'] as String),
    priority: value['priority'] as int? ?? 100,
    enabled: value['enabled'] as bool? ?? true,
    exception: value['exception'] as bool? ?? false,
  );
  static List<UserRoutingRule> validate(Iterable<UserRoutingRule> rules) {
    final result = rules.toList();
    if (result.length > 64 ||
        result.map((r) => r.id).toSet().length != result.length ||
        result.fold<int>(0, (sum, r) => sum + r.values.length) > 512 ||
        utf8.encode(jsonEncode(result.map((r) => r.toJson()).toList())).length >
            32768) {
      throw const FormatException(
        'Слишком большой набор правил или повторяющиеся идентификаторы.',
      );
    }
    result.sort((a, b) {
      if (a.exception != b.exception) return a.exception ? -1 : 1;
      final priority = b.priority.compareTo(a.priority);
      return priority != 0 ? priority : a.id.compareTo(b.id);
    });
    return List.unmodifiable(result);
  }
}

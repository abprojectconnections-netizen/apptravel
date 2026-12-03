import 'package:flutter/material.dart';

import 'core/analytics.dart';
import 'data/api_client.dart';
import 'data/models.dart';

/// Holds the API client and the signed-in user for the whole widget tree.
class SessionController extends ChangeNotifier {
  SessionController(this.api, {this.analytics = const NoopAnalytics()});
  final ApiClient api;
  final Analytics analytics;
  UserProfile? _user;
  UserProfile? get user => _user;
  bool get signedIn => _user != null;

  Future<void> login(String email, String password) async {
    await api.login(email, password);
    _user = await api.me();
    await analytics.setUserId('${_user!.id}');
    await analytics.logEvent('login');
    notifyListeners();
  }

  Future<void> register({required String email, required String password, required String firstName, required String lastName}) async {
    await api.register(email: email, password: password, firstName: firstName, lastName: lastName);
    _user = await api.me();
    await analytics.setUserId('${_user!.id}');
    await analytics.logEvent('sign_up');
    notifyListeners();
  }

  /// Re-reads the profile (e.g. after an admin approved a partner application, which changes the role).
  Future<void> refreshProfile() async {
    _user = await api.me();
    notifyListeners();
  }

  Future<void> logout() async {
    await api.logout();
    _user = null;
    await analytics.setUserId(null);
    notifyListeners();
  }
}

class AppScope extends InheritedNotifier<SessionController> {
  const AppScope({super.key, required SessionController session, required super.child}) : super(notifier: session);

  static SessionController of(BuildContext context) {
    final s = context.dependOnInheritedWidgetOfExactType<AppScope>()?.notifier;
    assert(s != null, 'AppScope missing above this context');
    return s!;
  }

  static ApiClient apiOf(BuildContext context) => of(context).api;
  static Analytics analyticsOf(BuildContext context) => of(context).analytics;
}

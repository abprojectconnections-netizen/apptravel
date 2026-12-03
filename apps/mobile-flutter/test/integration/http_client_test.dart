@TestOn('vm')
library;

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:tep_mobile/data/api_client.dart';
import 'package:tep_mobile/data/http_api_client.dart';
import 'package:tep_mobile/data/models.dart';

/// Contract test: the real HttpApiClient against a running services/api-go (APP_ENV=dev).
/// Run: TEP_API_URL=http://127.0.0.1:8080 flutter test test/integration
final _url = Platform.environment['TEP_API_URL'];

void main() {
  group('HttpApiClient ↔ services/api-go', () {
    late HttpApiClient api;
    setUp(() => api = HttpApiClient(baseUrl: _url!));

    test('catalog is public and shaped as the mock fixtures', () async {
      final d = await api.destinations();
      expect(d.length, 8);
      final page = await api.listings(type: 'hotel');
      expect(page.items.length, 11);
      expect((await api.listing(1)).amenities, isNotEmpty);
      await expectLater(api.listing(9999), throwsA(isA<ApiException>().having((e) => e.status, 'status', 404)));
      expect((await api.faqs()).length, 20);
    });

    test('portals: each role reaches its own API prefix and only that one', () async {
      Matcher status(int s) => throwsA(isA<ApiException>().having((e) => e.status, 'status', s));
      await api.login('staff@tep.dev', 'Passw0rd!');
      expect((await api.me()).role, 'staff');
      expect((await api.portal('GET', '/staff/v1/dashboard')).containsKey('openTickets'), isTrue);
      await expectLater(api.portal('GET', '/admin/v1/users'), status(403));
      await expectLater(api.portal('GET', '/partner/v1/dashboard'), status(403));
      await api.login('admin@tep.dev', 'Passw0rd!');
      final users = await api.portal('GET', '/admin/v1/users', query: {'role': 'staff'});
      expect(users['total'], 1);
      await api.login('partner@tep.dev', 'Passw0rd!');
      final listings = await api.portal('GET', '/partner/v1/listings');
      expect((listings['items'] as List).length, 4);
      await api.login('demo@tep.dev', 'Passw0rd!');
      await expectLater(api.portal('GET', '/partner/v1/listings'), status(403));
    });

    test('auth errors map to ApiException with code', () async {
      await expectLater(api.wallet(), throwsA(isA<ApiException>().having((e) => e.status, 'status', 401)));
      await expectLater(api.login('demo@tep.dev', 'nope'), throwsA(isA<ApiException>().having((e) => e.code, 'code', 'AUTH_UNAUTHENTICATED')));
    });

    test('trips: hand-planned trip with activities round-trips, then deletes', () async {
      await api.login('demo@tep.dev', 'Passw0rd!');
      final t = await api.saveTrip(source: 'manual', name: 'ทริปทดสอบ', destination: 'เชียงใหม่', startDate: '2027-01-10', days: 20, travelers: 2, budget: 0);
      expect(t.name, 'ทริปทดสอบ');
      final u = await api.addTripItem(t.id, day: 2, text: 'ดอยสุเทพ', place: 'วัดพระธาตุดอยสุเทพ', time: '08:00', endTime: '10:30');
      expect(u.itinerary!.days.single.day, 2);
      final read = await api.savedTrip(t.id);
      expect(read.startDate, '2027-01-10');
      expect(read.itinerary!.days.single.items.single.endTime, '10:30');
      await expectLater(api.addTripItem(t.id, day: 21, text: 'x'), throwsA(isA<ApiException>().having((e) => e.status, 'status', 422)));
      await api.deleteTrip(t.id);
      await expectLater(api.savedTrip(t.id), throwsA(isA<ApiException>().having((e) => e.status, 'status', 404)));
    });

    test('booking round-trips startDate / endDate / guests and rejects a past date', () async {
      await api.login('demo@tep.dev', 'Passw0rd!');
      final start = DateTime.now().add(const Duration(days: 5));
      final b = await api.createBooking(
          lines: [const BookingLine(1, 1)], startDate: start, endDate: start.add(const Duration(days: 2)), guests: 2, idempotencyKey: 'it-dates-${DateTime.now().microsecondsSinceEpoch}');
      final read = await api.booking(b.id);
      expect(read.guests, 2);
      expect(read.startDate, isNotNull);
      expect(read.endDate, isNotNull);
      await expectLater(
          api.createBooking(lines: [const BookingLine(1, 1)], startDate: DateTime.now().subtract(const Duration(days: 4)), idempotencyKey: 'it-past-${DateTime.now().microsecondsSinceEpoch}'),
          throwsA(isA<ApiException>().having((e) => e.status, 'status', 422)));
    });

    test('community write, groups, password change and account deletion (fresh user)', () async {
      final email = 'it-${DateTime.now().microsecondsSinceEpoch}@example.com';
      await api.register(email: email, password: 'FirstPass1', firstName: 'ทดสอบ', lastName: 'ระบบ');
      final p = await api.createPost(type: 'tip', destination: 'ภูเก็ต', text: 'ไปเช้าๆ คนน้อยและอากาศดีมาก');
      expect(p.displayName, startsWith('ทดสอบ'));
      await expectLater(api.createPost(type: 'story', destination: 'x', text: 'สั้น'), throwsA(isA<ApiException>().having((e) => e.status, 'status', 422)));
      await api.addComment(p.id, 'ความคิดเห็นแรก');
      final d = await api.postDetail(p.id);
      expect(d.comments.length, 1);
      expect(d.post.commentCount, 1);
      expect(await api.toggleSave(p.id), isTrue);
      expect((await api.postDetail(p.id)).post.saved, isTrue);
      final groups = await api.groups();
      expect(groups, isNotEmpty);
      final before = (await api.group(groups.first.id)).memberCount;
      expect(await api.toggleGroup(groups.first.id), isTrue);
      expect((await api.group(groups.first.id)).memberCount, before + 1);

      await expectLater(api.changePassword(currentPassword: 'wrong-pass', newPassword: 'SecondPass2'), throwsA(isA<ApiException>().having((e) => e.status, 'status', 422)));
      await api.changePassword(currentPassword: 'FirstPass1', newPassword: 'SecondPass2');
      await expectLater(api.me(), throwsA(isA<ApiException>().having((e) => e.status, 'status', 401)));
      await expectLater(api.login(email, 'FirstPass1'), throwsA(isA<ApiException>().having((e) => e.status, 'status', 401)));
      await api.login(email, 'SecondPass2');
      await api.deleteAccount();
      await expectLater(api.login(email, 'SecondPass2'), throwsA(isA<ApiException>().having((e) => e.status, 'status', 401)));
    });

    test('book → pay with wallet → cancel → refund (full journey)', () async {
      await api.login('demo@tep.dev', 'Passw0rd!');
      expect((await api.me()).email, 'demo@tep.dev');
      final before = (await api.wallet()).balance;
      final b = await api.createBooking(lines: [const BookingLine(7, 1)], idempotencyKey: 'it-${DateTime.now().microsecondsSinceEpoch}');
      expect(b.status, 'pending_payment');
      final pi = await api.createIntent(bookingId: b.id, method: 'wallet', idempotencyKey: 'pi-${DateTime.now().microsecondsSinceEpoch}');
      expect(pi.succeeded, isTrue);
      expect((await api.booking(b.id)).status, 'confirmed');
      expect((await api.wallet()).balance, closeTo(before - b.amount, 0.001));
      final c = await api.cancelBooking(b.id, 'integration test');
      expect(c.status, 'cancelled');
      expect((await api.wallet()).balance, closeTo(before, 0.001));
      await api.logout();
    });
  }, skip: _url == null ? 'set TEP_API_URL to run against a live API' : false);
}

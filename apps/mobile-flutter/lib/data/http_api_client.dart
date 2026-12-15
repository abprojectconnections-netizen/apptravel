import 'dart:convert';

import 'package:http/http.dart' as http;

import '../core/format.dart';
import 'api_client.dart';
import 'models.dart';
import 'models_engage.dart';
import 'token_store.dart';

/// Real HTTP client for services/api-go. The access token lives in memory only; the refresh token is also written
/// to [tokenStore] so a session survives an app restart (secure storage on devices, memory on web).
class HttpApiClient implements ApiClient {
  HttpApiClient({required this.baseUrl, http.Client? client, TokenStore? tokenStore})
      : _http = client ?? http.Client(),
        _store = tokenStore ?? MemoryTokenStore();

  final String baseUrl;
  final http.Client _http;
  final TokenStore _store;
  AuthTokens? _tokens;
  Future<bool>? _refreshing;

  Future<void> _setTokens(AuthTokens? t) async {
    _tokens = t;
    if (t == null || t.refreshToken.isEmpty) {
      await _store.clear();
    } else {
      await _store.writeRefreshToken(t.refreshToken);
    }
  }

  Uri _uri(String path, [Map<String, String?> query = const {}]) {
    final q = <String, String>{for (final e in query.entries) if (e.value != null && e.value!.isNotEmpty) e.key: e.value!};
    return Uri.parse('$baseUrl/v1$path').replace(queryParameters: q.isEmpty ? null : q);
  }

  Future<Map<String, Object?>> _call(
    String method,
    Uri uri, {
    Object? body,
    Map<String, String> headers = const {},
    bool auth = true,
    bool retry = true,
  }) async {
    final h = <String, String>{'Accept': 'application/json', if (body != null) 'Content-Type': 'application/json', ...headers};
    if (auth && _tokens != null) h['Authorization'] = 'Bearer ${_tokens!.accessToken}';
    final req = http.Request(method, uri)..headers.addAll(h);
    if (body != null) req.body = jsonEncode(body);
    http.Response res;
    try {
      res = await http.Response.fromStream(await _http.send(req).timeout(const Duration(seconds: 15)));
    } catch (_) {
      throw const ApiException(status: 0, code: 'NETWORK', title: 'Network error');
    }
    if (res.statusCode == 401 && auth && retry && _tokens != null && await _refresh()) {
      return _call(method, uri, body: body, headers: headers, auth: auth, retry: false);
    }
    final text = utf8.decode(res.bodyBytes);
    Map<String, Object?> json = const {};
    if (text.trim().isNotEmpty) {
      try {
        json = (jsonDecode(text) as Map).cast<String, Object?>();
      } catch (_) {
        throw ApiException(status: res.statusCode, code: 'BAD_RESPONSE', title: 'Unexpected response');
      }
    }
    if (res.statusCode >= 400) throw ApiException.fromJson(res.statusCode, json);
    return json;
  }

  @override
  Future<Json> portal(String method, String path, {Object? body, Map<String, String?> query = const {}}) {
    final q = <String, String>{for (final e in query.entries) if (e.value != null && e.value!.isNotEmpty) e.key: e.value!};
    return _call(method, Uri.parse('$baseUrl$path').replace(queryParameters: q.isEmpty ? null : q), body: body);
  }

  /// Single flight: the API rotates refresh tokens and treats reuse of an old one as theft (it revokes the whole
  /// family), so parallel 401s must share one refresh instead of each sending the same token.
  Future<bool> _refresh() {
    final t = _tokens;
    if (t == null) return Future.value(false);
    return _refreshing ??= _refreshWith(t.refreshToken).whenComplete(() => _refreshing = null);
  }

  Future<bool> _refreshWith(String refreshToken) async {
    try {
      final j = await _call('POST', _uri('/auth/refresh'), body: {'refreshToken': refreshToken}, auth: false, retry: false);
      await _setTokens(AuthTokens.fromJson(j));
      return true;
    } on ApiException catch (e) {
      // Only a definite "no" ends the session; a network error keeps the saved token for the next try.
      if (e.status != 0) await _setTokens(null);
      _tokens = null;
      return false;
    }
  }

  @override
  Future<bool> restoreSession() async {
    if (_tokens != null) return true;
    final saved = await _store.readRefreshToken();
    if (saved == null) return false;
    return _refreshing ??= _refreshWith(saved).whenComplete(() => _refreshing = null);
  }

  List<Map<String, Object?>> _items(Map<String, Object?> j) =>
      ((j['items'] as List?) ?? const []).map((e) => (e as Map).cast<String, Object?>()).toList();

  @override
  Future<void> login(String email, String password) async {
    final j = await _call('POST', _uri('/auth/login'), body: {'email': email, 'password': password}, auth: false);
    await _setTokens(AuthTokens.fromJson(j));
  }

  @override
  Future<void> register({required String email, required String password, required String firstName, required String lastName}) async {
    final j = await _call('POST', _uri('/auth/register'),
        body: {'email': email, 'password': password, 'firstName': firstName, 'lastName': lastName}, auth: false);
    await _setTokens(AuthTokens.fromJson(j));
  }

  @override
  Future<void> logout() async {
    final t = _tokens;
    try {
      if (t != null) await _call('POST', _uri('/auth/logout'), body: {'refreshToken': t.refreshToken}, retry: false);
    } on ApiException {
      // Best effort: local session is cleared regardless.
    } finally {
      await _setTokens(null);
    }
  }

  @override
  Future<UserProfile> me() async => UserProfile.fromJson(await _call('GET', _uri('/me')));

  @override
  Future<List<Destination>> destinations() async =>
      _items(await _call('GET', _uri('/catalog/destinations'), auth: false)).map(Destination.fromJson).toList();

  @override
  Future<ListingPage> listings({String? q, String? type, int? destinationId, String? cursor, int limit = 20}) async {
    final j = await _call(
      'GET',
      _uri('/catalog/listings', {'q': q, 'type': type, 'destinationId': destinationId?.toString(), 'cursor': cursor, 'limit': '$limit'}),
      auth: false,
    );
    return ListingPage(_items(j).map(ListingSummary.fromJson).toList(), nextCursor: j['nextCursor'] as String?);
  }

  @override
  Future<ListingDetail> listing(int id) async => ListingDetail.fromJson(await _call('GET', _uri('/catalog/listings/$id'), auth: false));

  @override
  Future<List<Faq>> faqs() async => _items(await _call('GET', _uri('/support/faqs'), auth: false)).map(Faq.fromJson).toList();

  @override
  Future<List<BookingSummary>> bookings({String? status}) async =>
      _items(await _call('GET', _uri('/bookings', {'status': status}))).map(BookingSummary.fromJson).toList();

  @override
  Future<BookingDetail> booking(int id) async => BookingDetail.fromJson(await _call('GET', _uri('/bookings/$id')));

  @override
  Future<BookingDetail> createBooking({
    required List<BookingLine> lines,
    String? couponCode,
    DateTime? startDate,
    DateTime? endDate,
    int guests = 1,
    required String idempotencyKey,
  }) async {
    final j = await _call('POST', _uri('/bookings'),
        body: {
          'lines': lines.map((l) => l.toJson()).toList(),
          if (couponCode != null && couponCode.isNotEmpty) 'couponCode': couponCode,
          if (startDate != null) 'startDate': isoDate(startDate),
          if (endDate != null) 'endDate': isoDate(endDate),
          'guests': guests,
        },
        headers: {'Idempotency-Key': idempotencyKey});
    return BookingDetail.fromJson(j);
  }

  @override
  Future<BookingDetail> cancelBooking(int id, String reason) async =>
      BookingDetail.fromJson(await _call('POST', _uri('/bookings/$id/cancel'), body: {'reason': reason}));

  @override
  Future<PaymentIntent> createIntent({required int bookingId, required String method, required String idempotencyKey}) async =>
      PaymentIntent.fromJson(await _call('POST', _uri('/payments/intents'),
          body: {'bookingId': bookingId, 'method': method}, headers: {'Idempotency-Key': idempotencyKey}));

  @override
  Future<PaymentIntent> intent(String id) async => PaymentIntent.fromJson(await _call('GET', _uri('/payments/intents/$id')));

  @override
  Future<Wallet> wallet() async => Wallet.fromJson(await _call('GET', _uri('/wallet')));

  @override
  Future<PaymentIntent> topUp(double amount) async =>
      PaymentIntent.fromJson(await _call('POST', _uri('/wallet/top-ups'), body: {'amount': amount, 'method': 'promptpay'}));

  // ---- engagement ----
  @override
  Future<UserSettings> settings() async => UserSettings.fromJson(await _call('GET', _uri('/me/settings')));

  @override
  Future<UserSettings> updateSettings(UserSettings s) async =>
      UserSettings.fromJson(await _call('PATCH', _uri('/me/settings'), body: s.toJson()));

  @override
  Future<List<Coupon>> coupons() async => _items(await _call('GET', _uri('/coupons'))).map(Coupon.fromJson).toList();

  @override
  Future<double> applyCoupon(String code, double bookingTotal) async {
    final j = await _call('POST', _uri('/coupons/${Uri.encodeComponent(code)}/apply'), body: {'bookingDraftTotal': bookingTotal});
    return (j['discount'] as num?)?.toDouble() ?? 0;
  }

  @override
  Future<List<AppNotification>> notifications() async =>
      _items(await _call('GET', _uri('/notifications'))).map(AppNotification.fromJson).toList();

  @override
  Future<void> markNotificationRead(int id) async {
    await _call('POST', _uri('/notifications/$id/read'));
  }

  @override
  Future<void> markAllNotificationsRead() async {
    await _call('POST', _uri('/notifications/read-all'));
  }

  @override
  Future<List<SavedTrip>> savedTrips() async => _items(await _call('GET', _uri('/trips/saved'))).map(SavedTrip.fromJson).toList();

  @override
  Future<SavedTrip> saveTrip({required String destination, required int days, required int travelers, required double budget, ItineraryResult? itinerary, String source = 'ai', String name = '', String startDate = ''}) async =>
      SavedTrip.fromJson(await _call('POST', _uri('/trips/saved'), body: {
        if (name.trim().isNotEmpty) 'name': name.trim(),
        if (startDate.isNotEmpty) 'startDate': startDate,
        'destination': destination,
        'days': days,
        'travelers': travelers,
        'budget': budget,
        'source': source,
        if (itinerary != null) 'itinerary': itinerary.toJson(),
      }));

  @override
  Future<SavedTrip> savedTrip(int id) async => SavedTrip.fromJson(await _call('GET', _uri('/trips/saved/$id')));

  @override
  Future<void> deleteTrip(int id) async {
    await _call('DELETE', _uri('/trips/saved/$id'));
  }

  @override
  Future<SavedTrip> addTripItem(int tripId, {required int day, required String text, String time = '', String endTime = '', String place = ''}) async =>
      SavedTrip.fromJson(await _call('POST', _uri('/trips/saved/$tripId/items'), body: {
        'day': day,
        'text': text,
        if (time.isNotEmpty) 'time': time,
        if (endTime.isNotEmpty) 'endTime': endTime,
        if (place.trim().isNotEmpty) 'place': place.trim(),
      }));

  @override
  Future<ItineraryJob> planItinerary(ItineraryRequest req) async {
    var job = ItineraryJob.fromJson(await _call('POST', _uri('/ai/itineraries'), body: req.toJson()));
    for (var i = 0; i < 10 && job.status == 'pending'; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 500));
      job = ItineraryJob.fromJson(await _call('GET', _uri('/ai/itineraries/jobs/${job.jobId}')));
    }
    return job;
  }

  @override
  Future<List<Review>> myReviews() async => _items(await _call('GET', _uri('/reviews'))).map(Review.fromJson).toList();

  @override
  Future<Review> createReview({required int listingId, required int rating, required String comment}) async =>
      Review.fromJson(await _call('POST', _uri('/reviews'), body: {'listingId': listingId, 'rating': rating, 'comment': comment}));

  @override
  Future<List<SupportTicket>> tickets() async => _items(await _call('GET', _uri('/support/tickets'))).map(SupportTicket.fromJson).toList();

  @override
  Future<SupportTicket> createTicket({required String subject, required String message}) async =>
      SupportTicket.fromJson(await _call('POST', _uri('/support/tickets'), body: {'subject': subject, 'message': message}));

  @override
  Future<List<Post>> feed({String mode = 'all', String? destination}) async =>
      _items(await _call('GET', _uri('/community/feed', {'mode': mode, 'destination': destination}))).map(Post.fromJson).toList();

  @override
  Future<LikeResult> toggleLike(int postId) async {
    final j = await _call('POST', _uri('/community/posts/$postId/like'));
    return LikeResult(j['liked'] as bool? ?? false, (j['likeCount'] as num?)?.toInt() ?? 0);
  }

  @override
  Future<bool> toggleSave(int postId) async => (await _call('POST', _uri('/community/posts/$postId/save')))['saved'] as bool? ?? false;

  @override
  Future<Post> createPost({required String type, required String destination, required String text, int? groupId}) async => Post.fromJson(
      await _call('POST', _uri('/community/posts'), body: {'type': type, 'destination': destination, 'text': text, if (groupId != null) 'groupId': groupId}));

  @override
  Future<PostDetail> postDetail(int postId) async => PostDetail.fromJson(await _call('GET', _uri('/community/posts/$postId')));

  @override
  Future<Comment> addComment(int postId, String text) async =>
      Comment.fromJson(await _call('POST', _uri('/community/posts/$postId/comments'), body: {'text': text}));

  @override
  Future<List<Group>> groups() async => _items(await _call('GET', _uri('/community/groups'))).map(Group.fromJson).toList();

  @override
  Future<Group> group(int id) async => Group.fromJson(await _call('GET', _uri('/community/groups/$id')));

  @override
  Future<bool> toggleGroup(int id) async => (await _call('POST', _uri('/community/groups/$id/join')))['joined'] as bool? ?? false;

  @override
  Future<void> changePassword({required String currentPassword, required String newPassword}) async {
    await _call('PUT', _uri('/auth/password'), body: {'currentPassword': currentPassword, 'newPassword': newPassword});
    _tokens = null; // the server revoked every session; the caller returns to the login screen
  }

  @override
  Future<void> deleteAccount() async {
    await _call('DELETE', _uri('/me'));
    _tokens = null;
  }
}

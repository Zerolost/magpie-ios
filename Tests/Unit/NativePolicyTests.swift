import Foundation
import XCTest
@testable import Magpie

final class NativePolicyTests: XCTestCase {
  func testHTTPSBaseURLNormalization() throws {
    let url: URL = try NativeEndpointPolicy.validatedBaseURL("https://example.com/magpie/")
    XCTAssertEqual(url.absoluteString, "https://example.com/magpie")
  }

  func testRemoteHTTPRejected() {
    XCTAssertThrowsError(try NativeEndpointPolicy.validatedBaseURL("http://example.com"))
  }

  func testPrivateHTTPAccepted() throws {
    for host: String in ["127.0.0.1", "10.0.0.8", "192.168.1.2", "172.16.0.4", "magpie.local"] {
      let url: URL = try NativeEndpointPolicy.validatedBaseURL("http://\(host):3430")
      XCTAssertEqual(url.host, host)
    }
  }

  func testCredentialsAndUnexpectedQueryRejected() {
    for input: String in ["https://user:password@example.com", "https://example.com?k=secret", "https://example.com#secret", "file:///tmp/config"] {
      XCTAssertThrowsError(try NativeEndpointPolicy.validatedBaseURL(input))
    }
  }

  func testWebKeySeparatedFromPersistedEndpoint() throws {
    let result: (endpoint: URL, webKey: String) = try NativeEndpointPolicy.parseRemoteSignInLink("https://example.com/magpie/?k=fixture-key-12345678")
    XCTAssertNil(result.endpoint.query)
    XCTAssertEqual(result.webKey, "fixture-key-12345678")
  }

  func testExtraSignInParametersRejected() {
    XCTAssertThrowsError(try NativeEndpointPolicy.parseRemoteSignInLink("https://example.com/?k=fixture-key&tracking=1"))
    XCTAssertThrowsError(try NativeEndpointPolicy.parseRemoteSignInLink("https://example.com/?k=fixture-key&k=another-key"))
  }

  func testWebKeyRejectsNewlineAndEmptyInput() {
    XCTAssertFalse(NativeEndpointPolicy.isValidWebKey(""))
    XCTAssertFalse(NativeEndpointPolicy.isValidWebKey("fixture\nsecret"))
    XCTAssertTrue(NativeEndpointPolicy.isValidWebKey("fixture-key-12345678"))
  }

  func testRepositoryRoundTripWithoutCredentials() throws {
    let root: URL = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
    let repository: NativeConnectionRepository = NativeConnectionRepository(rootURL: root)
    let value: NativeConnection = NativeConnection(name: "Fixture", endpoint: "https://example.com")
    try repository.save([value])
    XCTAssertEqual(repository.load(), [value])
    let contents: Data = try Data(contentsOf: root.appendingPathComponent("remote-connections.plist"))
    let decoded: Any = try PropertyListSerialization.propertyList(from: contents, options: [], format: nil)
    XCTAssertFalse(String(describing: decoded).contains("fixture-key"))
  }
}

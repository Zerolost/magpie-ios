import Foundation

struct NativeTailscaleProfile: Codable, Equatable {
  var hostname: String = "magpie-ios"
  var controlURL: String = ""
  var acceptRoutes: Bool = false
  var exitNode: String = ""

  static func httpsURL(_ raw: String) -> URL? {
    guard !raw.contains("\\"), raw.rangeOfCharacter(from: .whitespacesAndNewlines) == nil,
          raw.rangeOfCharacter(from: .controlCharacters) == nil,
          let parts: URLComponents = URLComponents(string: raw), parts.scheme?.lowercased() == "https",
          let host: String = parts.host, !host.isEmpty, parts.user == nil, parts.password == nil,
          (1...65535).contains(parts.port ?? 443), let url: URL = parts.url, url.host != nil else { return nil }
    return url
  }

  func validationError(port: Int) -> String? {
    guard hostname.range(of: "^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\\z", options: .regularExpression) != nil else {
      return "主机名请用 1 至 63 个英文字母、数字或短横线，首尾不能是短横线。"
    }
    if !controlURL.isEmpty {
      guard let url: URL = Self.httpsURL(controlURL), url.query == nil, url.fragment == nil else {
        return "请填写 HTTPS 控制服务器地址，去掉账号、密码、查询参数和片段，或留空使用官方服务。"
      }
    }
    guard exitNode.utf8.count <= 128 else { return "退出节点标识无效，请重新选择。" }
    guard port == 0 || (1024...65535).contains(port) else { return "分享端口应为 1024 至 65535 的整数。" }
    return nil
  }
}

enum NativeTailOperation: String, Encodable {
  case status, connect, disconnect, logout, configure, ping
}

struct NativeTailRequest: Encodable {
  let op: NativeTailOperation
  var hostname: String?
  var controlURL: String?
  var acceptRoutes: Bool?
  var exitNode: String?
  var sharePort: Int?
  var authKey: String?
  var peer: String?

  init(_ op: NativeTailOperation, profile: NativeTailscaleProfile? = nil, port: Int = 0, key: String = "", peer: String? = nil) {
    self.op = op
    self.peer = peer
    if let profile {
      hostname = profile.hostname
      controlURL = profile.controlURL
      acceptRoutes = profile.acceptRoutes
      exitNode = profile.exitNode
      sharePort = port
    }
    if op == .connect && !key.isEmpty { authKey = key }
  }
}

struct NativeTailscalePeer: Decodable, Identifiable, Equatable {
  private let stableID: String?
  let name: String?
  let dns: String?
  let ips: [String]?
  let online: Bool?
  let exit: Bool?
  let os: String?

  private enum CodingKeys: String, CodingKey {
    case stableID = "id"
    case name, dns, ips, online, exit, os
  }

  var id: String { stableID ?? "" }
  var title: String {
    if let name, !name.isEmpty { return name }
    if let dns, !dns.isEmpty { return dns }
    return ips?.first ?? id
  }
}

struct NativeTailResponse: Decodable {
  let state: String?
  let hostname: String?
  let controlURL: String?
  let authURL: String?
  let tailnet: String?
  let ips: [String]?
  let acceptRoutes: Bool?
  let exitNode: String?
  let sharePort: Int?
  let peers: [NativeTailscalePeer]?
  let ping: String?
  let error: String?
  let health: [String]?
  let version: String?

  private enum CodingKeys: String, CodingKey {
    case state, hostname, controlURL, authURL, tailnet, ips, acceptRoutes, exitNode, sharePort, peers, ping, error, health, version
  }

  init(from decoder: Decoder) throws {
    let values: KeyedDecodingContainer<CodingKeys> = try decoder.container(keyedBy: CodingKeys.self)
    state = try values.decodeIfPresent(String.self, forKey: .state)
    hostname = try values.decodeIfPresent(String.self, forKey: .hostname)
    controlURL = try values.decodeIfPresent(String.self, forKey: .controlURL)
    authURL = try values.decodeIfPresent(String.self, forKey: .authURL)
    tailnet = try values.decodeIfPresent(String.self, forKey: .tailnet)
    ips = values.contains(.ips) ? try values.decodeIfPresent([String].self, forKey: .ips) ?? [] : nil
    acceptRoutes = try values.decodeIfPresent(Bool.self, forKey: .acceptRoutes)
    exitNode = try values.decodeIfPresent(String.self, forKey: .exitNode)
    sharePort = try values.decodeIfPresent(Int.self, forKey: .sharePort)
    peers = values.contains(.peers) ? try values.decodeIfPresent([NativeTailscalePeer].self, forKey: .peers) ?? [] : nil
    ping = try values.decodeIfPresent(String.self, forKey: .ping)
    error = try values.decodeIfPresent(String.self, forKey: .error)
    health = values.contains(.health) ? try values.decodeIfPresent([String].self, forKey: .health) ?? [] : nil
    version = try values.decodeIfPresent(String.self, forKey: .version)
  }
}

struct NativeTailStatus: Equatable {
  var state: String = "Off"
  var hostname: String = ""
  var tailnet: String = ""
  var ips: [String] = []
  var sharePort: Int = 0
  var peers: [NativeTailscalePeer] = []
  var health: [String] = []
  var version: String = ""
  var loginURL: URL?

  var title: String {
    switch state {
    case "Running": return "已连接"
    case "Starting": return "正在连接"
    case "NeedsLogin": return "等待登录"
    case "NeedsMachineAuth": return "等待管理员批准设备"
    case "Stopped", "Off": return "已断开"
    case "NoState", "InUseOtherUser": return "暂不可用"
    default: return "未知状态（\(state)）"
    }
  }

  var apiAddress: String? {
    guard state == "Running", (1024...65535).contains(sharePort) else { return nil }
    for ip in ips {
      let octets: [Substring] = ip.split(separator: ".", omittingEmptySubsequences: false)
      guard octets.count == 4, octets[0] == "100", let second: Int = Int(octets[1]),
            (64...127).contains(second), octets.allSatisfy(Self.isOctet) else { continue }
      return "https://\(ip):\(sharePort)/v1"
    }
    return nil
  }

  private static func isOctet(_ part: Substring) -> Bool {
    guard let byte: UInt8 = UInt8(part) else { return false }
    return String(byte) == part
  }
}

extension NativeTailStatus {
  mutating func updateDevices(_ reply: NativeTailResponse) {
    if let peers: [NativeTailscalePeer] = reply.peers {
      var seen: Set<String> = []
      self.peers = peers.filter { !$0.id.isEmpty && seen.insert($0.id).inserted }
    }
    ips = reply.ips ?? ips
    tailnet = reply.tailnet ?? tailnet
    hostname = reply.hostname ?? hostname
  }
}

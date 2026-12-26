import CryptoKit
import Foundation

func base64(_ path: String) throws -> Data {
  let source = try String(contentsOfFile: path, encoding: .utf8)
  guard let bytes = Data(base64Encoded: source.trimmingCharacters(in: .whitespacesAndNewlines))
  else {
    throw CocoaError(.fileReadCorruptFile)
  }
  return bytes
}

let arguments = CommandLine.arguments
let key = try Curve25519.Signing.PublicKey(rawRepresentation: base64(arguments[1]))
let image = try Data(contentsOf: URL(fileURLWithPath: arguments[2]))
guard key.isValidSignature(try base64(arguments[2] + ".sig"), for: image) else {
  print("Invalid update signature")
  exit(1)
}
print("Update signature verified")

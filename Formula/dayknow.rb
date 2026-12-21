class Dayknow < Formula
  desc "Local-first Markdown knowledge base for people and AI agents"
  homepage "https://github.com/sanm00/dayKnow"
  url "https://github.com/sanm00/dayKnow.git", revision: "5625fcb39b7bb620b5d0706ca10966b7df195ce3"
  version "1.0.0"

  depends_on "go" => :build

  def install
    ENV["CGO_ENABLED"] = "0"
    system "go", "build", *std_go_args(output: bin/"dk"), "./cmd/dk"
    pkgshare.install "skills", "docs"
  end

  test do
    ENV["DAYKNOW_HOME"] = (testpath/".dayknow").to_s
    system bin/"dk", "init"
    assert_match "FTS5", shell_output("#{bin}/dk doctor")
  end
end

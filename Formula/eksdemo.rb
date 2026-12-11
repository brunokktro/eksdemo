class Eksdemo < Formula
  desc "Easy button for learning, testing and demoing Amazon EKS (maintained fork)"
  homepage "https://github.com/brunokktro/eksdemo"
  version "0.19.0"
  license "MIT-0"

  depends_on "eksctl"

  on_macos do
    on_arm do
      url "https://github.com/brunokktro/eksdemo/releases/download/v0.19.0/eksdemo_Darwin_arm64.tar.gz"
      sha256 "5d43e3ee03533fac10cd0fc12804baff58a9aeebbe0e62eeb9ca4b1278b3abe3"
    end
    on_intel do
      url "https://github.com/brunokktro/eksdemo/releases/download/v0.19.0/eksdemo_Darwin_x86_64.tar.gz"
      sha256 "c220f926ef3de0b0f285c6066b3382ca3b3e247af71ea7d969db4a379e345854"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/brunokktro/eksdemo/releases/download/v0.19.0/eksdemo_Linux_arm64.tar.gz"
      sha256 "b9f0586b11fb459b95489e928236a6f57e2aec6fca96f26bf727917b37c2eb3f"
    end
    on_intel do
      url "https://github.com/brunokktro/eksdemo/releases/download/v0.19.0/eksdemo_Linux_x86_64.tar.gz"
      sha256 "4e81fb63e4bc03a387b9eab41d84f87d9da32dfcb5483a9d97c9138982cb6a1c"
    end
  end

  def install
    bin.install "eksdemo"
    bash_completion.install "completions/eksdemo.bash" => "eksdemo"
    zsh_completion.install "completions/eksdemo.zsh" => "_eksdemo"
    fish_completion.install "completions/eksdemo.fish"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/eksdemo version")
  end
end

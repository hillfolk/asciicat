package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "asciicat",
	Short: "현재 레포의 코드·이슈·PR·액션을 다루는 터미널 깃허브 뷰어",
	Long: `asciicat은 현재 레포를 터미널에서 탐색하는 깃허브 뷰어입니다.

탭:
  코드    레포의 파일과 디렉터리를 탐색합니다.
  이슈    이슈 목록과 상세 내용을 확인합니다.
  PR      풀 리퀘스트 목록과 상세 내용을 확인합니다.
  액션    워크플로 실행 현황을 확인합니다.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

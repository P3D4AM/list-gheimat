// diskusage.go — (۳.۰ Wizard گام ۲) فضای دیسکِ مسیر داده‌ها
package main

type diskUsageInfo struct {
        Free  int64 `json:"free"`
        Total int64 `json:"total"`
}

/* diskUsage — فضای آزاد/کل دیسکِ حاوی مسیر (پوشه باید وجود داشته باشد) */
func diskUsage(path string) (*diskUsageInfo, error) {
        free, total, err := diskUsageSys(path)
        if err != nil {
                return nil, err
        }
        return &diskUsageInfo{Free: free, Total: total}, nil
}

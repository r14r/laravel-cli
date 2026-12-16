package builder

import (
 "fmt"
 "os"
 "path/filepath"
 "strings"
)

// PruneProductionVendor removes only known package development artifacts from an
// isolated Composer vendor tree. It never removes runtime PHP, translations,
// Composer autoload metadata, license notices, or arbitrary nested test dirs.
func PruneProductionVendor(distDir string) (int, error) {
 vendor := filepath.Join(distDir, "vendor")
 if _, err := os.Stat(filepath.Join(vendor, "autoload.php")); err != nil { return 0, fmt.Errorf("invalid production vendor: %w", err) }
 if _, err := os.Stat(filepath.Join(vendor, "composer")); err != nil { return 0, fmt.Errorf("missing vendor/composer: %w", err) }
 count := 0
 packages, err := os.ReadDir(vendor)
 if err != nil { return 0, err }
 for _, namespace := range packages {
  if !namespace.IsDir() || namespace.Type()&os.ModeSymlink != 0 || namespace.Name()=="composer" { continue }
  entries, err := os.ReadDir(filepath.Join(vendor, namespace.Name()))
  if err != nil { return count, err }
  for _, entry := range entries {
   if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 { continue }
   pkg := filepath.Join(vendor, namespace.Name(), entry.Name())
   if _, err := os.Stat(filepath.Join(pkg, "composer.json")); err != nil { continue }
   for _, name := range []string{"tests","Tests","test","Test","docs","Docs","doc","Doc","examples","Examples","example","Example","benchmarks","Benchmarks",".github",".gitlab"} {
    dir := filepath.Join(pkg,name)
    fi, err := os.Lstat(dir); if os.IsNotExist(err) { continue }; if err != nil { return count,err }
    if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 { continue }
    protected := false
    err=filepath.Walk(dir, func(p string, info os.FileInfo, walkErr error) error {
     if walkErr != nil { return walkErr }
     if info.Mode().IsRegular() {
      n:=strings.ToLower(info.Name())
      for _, prefix:=range []string{"license","licence","copying","notice","copyright"} { if strings.HasPrefix(n,prefix) { protected=true; return filepath.SkipAll } }
     }
     return nil
    })
    if err != nil { return count, err }
    if !protected {
     n,err:=countFiles(dir); if err != nil{return count,err}
     if err:=os.RemoveAll(dir);err!=nil{return count,err};count+=n
    }
   }
   hasLicense:=false
   for _, name:=range []string{"license","licence","copying"} {
    matches,_:=filepath.Glob(filepath.Join(pkg,"*"))
    for _, m:=range matches { if info,err:=os.Lstat(m);err==nil && info.Mode().IsRegular() && strings.HasPrefix(strings.ToLower(filepath.Base(m)),name) { hasLicense=true;break } }
    if hasLicense {break}
   }
   entries,err:=os.ReadDir(pkg);if err!=nil{return count,err}
   for _,file:=range entries {
    if !file.Type().IsRegular() {continue}
    n:=strings.ToLower(file.Name())
    removable:=map[string]bool{".editorconfig":true,".gitignore":true,".gitattributes":true,".phpstorm.meta.php":true,".deepsource.toml":true,"phpmd.yml":true,"phpunit.xml":true,"phpunit.xml.dist":true,"phpstan.neon":true,"phpstan.neon.dist":true,"psalm.xml":true,"psalm.xml.dist":true}
    if hasLicense {for _,doc:=range []string{"readme.md","readme.rst","changelog.md","changes.md","upgrading.md","contributing.md","security.md","agents.md","claude.md"} {if n==doc {removable[n]=true}}}
    if removable[n] {if err:=os.Remove(filepath.Join(pkg,file.Name()));err!=nil{return count,err};count++}
   }
  }
 }
 // Monolog ships test-only classes in its source tree.
 monologTests:=filepath.Join(vendor,"monolog","monolog","src","Monolog","Test")
 if fi,err:=os.Lstat(monologTests);err==nil && fi.IsDir()&&fi.Mode()&os.ModeSymlink==0 {
  protected:=false
  _=filepath.Walk(monologTests,func(p string,info os.FileInfo,e error)error{if e!=nil{return e};n:=strings.ToLower(info.Name());for _,prefix:=range []string{"license","licence","copying","notice","copyright"}{if info.Mode().IsRegular()&&strings.HasPrefix(n,prefix){protected=true;return filepath.SkipAll}};return nil})
  if !protected {n,err:=countFiles(monologTests);if err!=nil{return count,err};if err:=os.RemoveAll(monologTests);err!=nil{return count,err};count+=n}
 }
 return count,nil
}
func countFiles(root string)(int,error){
 n:=0
 err:=filepath.Walk(root,func(p string,info os.FileInfo,e error)error{if e!=nil{return e};if !info.IsDir(){n++};return nil})
 return n,err
}

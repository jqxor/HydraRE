#!/usr/bin/env python3
"""Build the current host's local-Web HydraRe; no device or business task is started."""
import argparse,json,os,platform,shutil,subprocess,zipfile,tarfile
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
def run(*args):subprocess.run([str(a) for a in args],cwd=ROOT,check=True)
def detect_version(explicit):
 if explicit:return explicit.strip()
 try:
  tag=subprocess.check_output(['git','describe','--tags','--exact-match','HEAD'],cwd=ROOT,stderr=subprocess.DEVNULL,text=True).strip()
  if tag:return tag
 except Exception:pass
 try:
  desc=subprocess.check_output(['git','describe','--tags','--always','--dirty'],cwd=ROOT,stderr=subprocess.DEVNULL,text=True).strip()
  if desc:return desc
 except Exception:pass
 try:
  return str(json.loads((ROOT/'desktop'/'package.json').read_text(encoding='utf-8')).get('version') or 'dev')
 except Exception:return 'dev'
def main():
 p=argparse.ArgumentParser();p.add_argument('--package',action='store_true');p.add_argument('--skip-web',action='store_true');p.add_argument('--output',default='release');p.add_argument('--version',default='');p.add_argument('--update-repo',default='');args=p.parse_args()
 version=detect_version(args.version)
 update_repo=(args.update_repo or os.environ.get('GITHUB_REPOSITORY','')).strip()
 if update_repo and (update_repo.count('/')!=1 or any(c.isspace() for c in update_repo) or not all(update_repo.split('/'))):
  raise SystemExit('更新仓库必须为 owner/repo 格式（可用 --update-repo 或 GITHUB_REPOSITORY 指定）')
 run(os.environ.get('PYTHON',os.sys.executable),'android-capture/build.py','--check')
 system=platform.system();suffix='.exe' if system=='Windows' else ''
 if not args.skip_web:
  npm=shutil.which('npm.cmd' if system=='Windows' else 'npm')
  if not npm:raise SystemExit('npm is required only to build the frontend')
  if system=='Windows':run('cmd.exe','/d','/c',npm,'--prefix','web','run','build')
  else:run(npm,'--prefix','web','run','build')
 (ROOT/'bin').mkdir(exist_ok=True)
 ldflags=f'-X hydrare/internal/platform.AppVersion={version}'
 if update_repo:ldflags+=' -X hydrare/internal/platform.UpdateRepo='+update_repo
 run('go','build','-trimpath','-ldflags',ldflags,'-o',ROOT/'bin'/('hydrare'+suffix),'./cmd/hydrare')
 if not args.package:return
 goos=subprocess.check_output(['go','env','GOOS'],cwd=ROOT,text=True).strip();arch=subprocess.check_output(['go','env','GOARCH'],cwd=ROOT,text=True).strip()
 folder=ROOT/args.output/f'hydrare-{goos}-{arch}'
 if folder.exists():raise SystemExit('Release directory already exists; choose another --output')
 folder.mkdir(parents=True)
 shutil.copy2(ROOT/'bin'/('hydrare'+suffix),folder/('hydrare'+suffix));shutil.copytree(ROOT/'web/dist',folder/'web/dist')
 for document in ('README.md','README.en.md','LICENSE','NOTICE'):
  shutil.copy2(ROOT/document,folder/document)
 if (ROOT/'assets').is_dir(): shutil.copytree(ROOT/'assets',folder/'assets')
 shutil.copy2(ROOT/'launchers'/('start-hydrare.bat' if system=='Windows' else 'start-hydrare.command'),folder/('start-hydrare.bat' if system=='Windows' else 'start-hydrare.command'))
 # README logo/attributions remain usable offline. No user data or private key is copied.
 shutil.copytree(ROOT/'web/public/brand',folder/'web/public/brand');shutil.copytree(ROOT/'web/public/fonts',folder/'web/public/fonts')
 (folder/'android-capture').mkdir();shutil.copy2(ROOT/'android-capture/LICENSE',folder/'android-capture/LICENSE');shutil.copy2(ROOT/'android-capture/THIRD_PARTY.md',folder/'android-capture/THIRD_PARTY.md')
 if system=='Windows':
  with zipfile.ZipFile(str(folder)+'.zip','w',zipfile.ZIP_DEFLATED) as archive:
   for path in sorted(folder.rglob('*')):
    if path.is_file():archive.write(path,path.relative_to(folder.parent))
 else:
  with tarfile.open(str(folder)+'.tar.gz','w:gz') as archive:archive.add(folder,arcname=folder.name)
 print('Release:',folder)
if __name__=='__main__':main()

import{d as e,n as t}from"./tools-Cxd3nFRd.js";import{$ as n,F as r,H as i,L as a,Mt as o,Nt as s,P as c,Q as l,_ as u,ct as d,d as f,ht as p,l as m,rt as h,u as g,v as _}from"./runtime-core.esm-bundler-CqAG8Bfi.js";import{t as v}from"./snackbar-CsYKYI8l.js";import{t as y}from"./global-D6viLe4R.js";import{n as b}from"./VImg-KiXTeaeq.js";import{t as x}from"./VRow-DdQJxv2X.js";import{t as S}from"./preview-Dwv3c8b0.js";import{D as C,K as w,O as T,R as E,V as D,z as O}from"./index-ChASIzxm.js";import{t as k}from"./VAlert-Bp9V6nvF.js";import{t as A}from"./VTextField-CXW1HPeu.js";import{t as j}from"./VSelect-CuGwiKS_.js";import{t as M}from"./tools-ChLDtppS.js";var N={class:`card-header`},P=C({__name:`token`,setup(C){let{t:P}=w(),F=y(),I=m(()=>T(F.theme)),L=m(()=>e(F.language)),R=d({expiration:void 0}),z=[{title:P(`tools.token.select.day`),value:24},{title:P(`tools.token.select.week`),value:168},{title:P(`tools.token.select.month`),value:720},{title:P(`tools.token.select.year`),value:8760},{title:P(`tools.token.select.permanent`),value:0}];d(!1);let B=d(``),V=()=>{R.value.expiration===void 0?v(P(`tools.token.noSelected`),`error`):M.token.post(R.value).then(e=>{B.value=e.data,R.value.expiration=void 0,v(e.message,`success`)})},H=d(`\`\`\`python [id:Python]
# pip install dmp-sdk-python (安装python-sdk)
from dmp_sdk_python import DMPClient

# 初始化客户端（通过 token 认证）
client = DMPClient("http://your-server:80", "your-token")


# 链式调用: client.模块.方法()
users = client.user.list_users()
print(users.rows)

rooms = client.room.list()
print(rooms.rows)

room_info = client.rm.get(room_id=8)
print(room_info)

mods = client.mod.get_enabled(roomID=8, worldID=24)
print(mods)

sys_info = client.pt.os_info()
print(sys_info)

cpu_usage = client.dashboard.get_sys_info()['cpu']
print(cpu_usage)
\`\`\``),U=d(`\`\`\`golang [id:Golang]
package main

import (
  "fmt"
  "net/http"
  "io"
)

func main() {
  token := "your token"
  url := "http://{ip}:{port}"
  method := "GET"
  //中文
  lang := "zh"
  //English
  //lang := "en"

  client := &http.Client{}
  req, err := http.NewRequest(method, url, nil)

  if err != nil {
    fmt.Println(err)
    return
  }
  req.Header.Add("X-DMP-TOKEN", token)
  req.Header.Add("X-I18n-Lang", lang)

  res, err := client.Do(req)
  if err != nil {
    fmt.Println(err)
    return
  }
  defer res.Body.Close()

  body, err := io.ReadAll(res.Body)
  if err != nil {
    fmt.Println(err)
    return
  }
  fmt.Println(string(body))
}
\`\`\``),W=d(`\`\`\`java [id:Java]
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.HttpURLConnection;
import java.net.URL;

public class Main {
    public static void main(String[] args) {
        try {
            // 定义请求的 URL
            String url = "http://{ip}:{port}";
            // 定义 token 和语言
            String token = "your token";
            String lang = "zh"; // 中文
            // String lang = "en"; // English

            // 创建 URL 对象
            URL apiUrl = new URL(url);
            // 打开连接
            HttpURLConnection connection = (HttpURLConnection) apiUrl.openConnection();
            // 设置请求方法
            connection.setRequestMethod("GET");
            // 添加请求头
            connection.setRequestProperty("X-DMP-TOKEN", token);
            connection.setRequestProperty("X-I18n-Lang", lang);

            // 获取响应码
            int responseCode = connection.getResponseCode();
            System.out.println("Response Code: " + responseCode);

            // 读取响应内容
            BufferedReader in = new BufferedReader(new InputStreamReader(connection.getInputStream()));
            String inputLine;
            StringBuilder response = new StringBuilder();

            while ((inputLine = in.readLine()) != null) {
                response.append(inputLine);
            }
            in.close();

            // 打印响应内容
            System.out.println("Response Body: " + response.toString());
        } catch (Exception e) {
            e.printStackTrace();
        }
    }
}
\`\`\``),G=d("```bash [id:cURL]\ncurl --location --globoff 'http://{ip}:{port}' \\\n--header 'X-DMP-TOKEN: token' \\\n--header 'X-I18n-Lang: lang'\n```"),K=d(`\`\`\`powershell [id:PowerShell]
$headers = New-Object "System.Collections.Generic.Dictionary[[String],[String]]"
$headers.Add("X-DMP-TOKEN", "token")
$headers.Add("X-I18n-Lang", "lang")

$response = Invoke-RestMethod 'http://{ip}:{port}' -Method 'GET' -Headers $headers
$response | ConvertTo-JSON
\`\`\``),q=H.value+`

`+U.value+`

`+W.value+`

`+G.value+`

`+K.value,J=d(window.innerHeight),Y=t(()=>{J.value=window.innerHeight},200),X=()=>Math.max(2,Math.floor(J.value-150));return c(async()=>{window.addEventListener(`resize`,Y)}),r(()=>{window.removeEventListener(`resize`,Y)}),(e,t)=>{let r=i(`copy`);return a(),f(E,{height:X()},{default:l(()=>[_(D,null,{default:l(()=>[g(`div`,N,[g(`span`,null,s(p(P)(`tools.token.title`)),1)])]),_:1}),_(O,{class:`mx-2`},{default:l(()=>[_(x,{class:`mt-4`},{default:l(()=>[_(k,{color:`warning`,density:`compact`},{default:l(()=>[u(s(p(P)(`tools.token.tip`)),1)]),_:1})]),_:1}),p(B)===``?(a(),f(x,{key:0,class:`mt-8 d-flex align-center`},{default:l(()=>[_(j,{modelValue:p(R).expiration,"onUpdate:modelValue":t[0]||=e=>p(R).expiration=e,label:p(P)(`tools.token.select.label`),items:z},null,8,[`modelValue`,`label`]),_(b,{size:`large`,class:`ml-4`,onClick:V},{default:l(()=>[u(s(p(P)(`tools.token.create`)),1)]),_:1})]),_:1})):(a(),f(x,{key:1,class:`mt-8`},{default:l(()=>[_(A,{modelValue:p(B),"onUpdate:modelValue":t[1]||=e=>h(B)?B.value=e:null,placeholder:p(P)(`placeholders.tools.token`)},{"append-inner":l(()=>[n(_(b,{variant:`text`,icon:`ri-file-copy-line`},null,512),[[r,p(B)]])]),_:1},8,[`modelValue`,`placeholder`])]),_:1})),_(x,{class:`mt-8`},{default:l(()=>[_(p(S),{"model-value":q,theme:p(I),language:p(L),"preview-theme":`github`,class:`mdp`,style:o({"overflow-y":`auto`,height:X()-220+`px`})},null,8,[`theme`,`language`,`style`])]),_:1})]),_:1})]),_:1},8,[`height`])}}},[[`__scopeId`,`data-v-f38718e3`]]);export{P as default};
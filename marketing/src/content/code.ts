export function curlCode(text: string): string {
  return `curl -X POST "$BASE/devices/$DEVICE/messages" \\
  -H "Authorization: Bearer $KEY" \\
  -H 'Content-Type: application/json' \\
  -d '{
    "to": "628111222333",
    "text": "${text}"
  }'

HTTP/1.1 202 Accepted
{
  "id": "msg_Hy3Rk8Pw2Nq5Tv7a",
  "status": "queued"
}`;
}

import { opcpay } from 'opcpay'

if (!process.env.opcpay_api_key?.trim()) {
  console.error('Missing server environment variable opcpay_api_key')
  process.exit(1)
}
try {
  const client = new opcpay()
  const { provider_configured, capabilities } = await client.capabilities()
  const { capability_status, billing_mode, charging_options } = await client.product()
  const packages = charging_options.map(({ sku_id, price, currency, quota_unit, quota_amount }) =>
    ({ sku_id, price, currency, quota_unit, quota_amount }))
  console.log(JSON.stringify({ provider_configured, capabilities, capability_status, billing_mode, packages }, null, 2))
} catch {
  console.error('OPCPay read-only check failed')
  process.exitCode = 1
}

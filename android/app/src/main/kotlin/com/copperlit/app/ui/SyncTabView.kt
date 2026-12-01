package com.copperlit.app.ui

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.text.Editable
import android.text.InputType
import android.text.TextWatcher
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Switch
import android.widget.TextView
import com.copperlit.app.R
import com.copperlit.app.sync.GoogleAuth
import com.copperlit.app.sync.LanClient
import com.copperlit.app.sync.StoredDriveAuth

/**
 * Google Drive (Play Store 1-tap + optional custom OAuth) & Desktop LAN instant sync panel.
 */
class SyncTabView(
    context: Context,
    private val callbacks: Callbacks,
) : ScrollView(context) {

    interface Callbacks {
        fun onSignInGooglePlay()
        fun onSignInGoogleCustom(clientId: String, clientSecret: String)
        fun onSyncDriveNow()
        fun onDisconnectDrive()
        fun onSaveAndSyncLan(url: String, token: String)
        fun onToggleLanAutoSync(enabled: Boolean)
        fun onClearLan()
    }

    private val driveBadge: TextView
    private val driveAccountText: TextView
    private val driveSummaryText: TextView
    private val driveSignInBtn: TextView
    private val driveSyncNowBtn: TextView
    private val driveDisconnectBtn: TextView
    private val advToggleBtn: TextView
    private val advBox: LinearLayout
    private val clientIdInput: EditText
    private val clientSecretInput: EditText
    private var showAdv = false

    private val lanBadge: TextView
    private val lanPairInput: EditText
    private val lanUrlInput: EditText
    private val lanTokenInput: EditText
    private val lanAutoSwitch: Switch
    private val lanStatusText: TextView
    private var suppressLanSwitch = false

    init {
        val ctx = context
        val col = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(ctx, 14)
            setPadding(p, p, p, UiHelpers.dp(ctx, 24))
        }

        // Card 1: Google Drive Sync
        val driveCard = UiHelpers.makeCard(ctx, padDp = 15)
        val dHdr = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val dTitle = UiHelpers.makeLabel(ctx, "Google Drive Sync", sizeSp = 16f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        driveBadge = UiHelpers.makePill(
            ctx,
            "Off",
            Color.argb(40, 125, 139, 158),
            UiHelpers.c(ctx, R.color.ink_secondary),
        )
        dHdr.addView(dTitle)
        dHdr.addView(driveBadge)

        driveAccountText = UiHelpers.makeLabel(
            ctx,
            "Keeps problems, timer & study sessions synced privately in your own Google Drive App Data folder.",
            sizeSp = 12.5f,
            colorRes = R.color.ink_secondary,
        )
        driveSummaryText = UiHelpers.makeLabel(ctx, "", sizeSp = 12f, colorRes = R.color.ink_muted)

        val dBtnRow = LinearLayout(ctx).apply { orientation = LinearLayout.HORIZONTAL }
        driveSignInBtn = UiHelpers.makeButton(ctx, "Sign in with Google Drive", R.drawable.bg_btn_primary) {
            callbacks.onSignInGooglePlay()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        driveSyncNowBtn = UiHelpers.makeButton(ctx, "Sync Now", R.drawable.bg_btn_primary) {
            callbacks.onSyncDriveNow()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        driveDisconnectBtn = UiHelpers.makeButton(ctx, "Disconnect", R.drawable.bg_btn_secondary) {
            callbacks.onDisconnectDrive()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f)
        }
        dBtnRow.addView(driveSignInBtn)
        dBtnRow.addView(driveSyncNowBtn)
        dBtnRow.addView(driveDisconnectBtn)

        advToggleBtn = UiHelpers.makeButton(ctx, "Advanced: Custom OAuth (Self-Host / Dev)", R.drawable.bg_btn_secondary, compact = true) {
            showAdv = !showAdv
            advBox.visibility = if (showAdv) View.VISIBLE else View.GONE
        }
        advBox = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            visibility = View.GONE
        }
        clientIdInput = UiHelpers.makeInput(ctx, "Google Desktop OAuth Client ID")
        clientSecretInput = UiHelpers.makeInput(
            ctx,
            "Client Secret (optional)",
            "",
            InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD,
        )
        val customBtn = UiHelpers.makeButton(ctx, "Sign in with Custom Client ID", R.drawable.bg_btn_secondary, compact = true) {
            callbacks.onSignInGoogleCustom(clientIdInput.text.toString(), clientSecretInput.text.toString())
        }
        val consoleBtn = UiHelpers.makeButton(ctx, "Google Cloud Credentials ↗", R.drawable.bg_btn_secondary, compact = true) {
            UiHelpers.openExternalUrl(ctx, "https://console.cloud.google.com/apis/credentials")
        }
        advBox.addView(UiHelpers.space(ctx, heightDp = 10))
        advBox.addView(
            UiHelpers.makeLabel(
                ctx,
                "Optional for custom/dev APKs without a registered Play Store Android OAuth client:",
                sizeSp = 11.5f,
                colorRes = R.color.ink_muted,
            ),
        )
        advBox.addView(UiHelpers.space(ctx, heightDp = 6))
        advBox.addView(clientIdInput)
        advBox.addView(UiHelpers.space(ctx, heightDp = 8))
        advBox.addView(clientSecretInput)
        advBox.addView(UiHelpers.space(ctx, heightDp = 8))
        advBox.addView(customBtn)
        advBox.addView(UiHelpers.space(ctx, heightDp = 6))
        advBox.addView(consoleBtn)

        driveCard.addView(dHdr)
        driveCard.addView(UiHelpers.space(ctx, heightDp = 6))
        driveCard.addView(driveAccountText)
        driveCard.addView(UiHelpers.space(ctx, heightDp = 4))
        driveCard.addView(driveSummaryText)
        driveCard.addView(UiHelpers.space(ctx, heightDp = 12))
        driveCard.addView(dBtnRow)
        driveCard.addView(UiHelpers.space(ctx, heightDp = 8))
        driveCard.addView(advToggleBtn)
        driveCard.addView(advBox)

        // Card 2: Instant LAN / Tailscale Desktop Sync
        val lanCard = UiHelpers.makeCard(ctx, padDp = 15)
        val lHdr = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val lTitle = UiHelpers.makeLabel(ctx, "Instant Desktop LAN Sync", sizeSp = 16f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        lanBadge = UiHelpers.makePill(
            ctx,
            "Off",
            Color.argb(40, 125, 139, 158),
            UiHelpers.c(ctx, R.color.ink_secondary),
        )
        lHdr.addView(lTitle)
        lHdr.addView(lanBadge)

        lanPairInput = UiHelpers.makeInput(ctx, "Quick Pair: paste PC link (http://192.168.../?token=...)")
        lanUrlInput = UiHelpers.makeInput(ctx, "PC URL (e.g. http://192.168.1.25:18421)")
        lanTokenInput = UiHelpers.makeInput(ctx, "12-char Pairing Token")

        lanPairInput.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) = Unit
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) = Unit
            override fun afterTextChanged(s: Editable?) {
                val parsed = LanClient.parsePairInput(s?.toString().orEmpty()) ?: return
                if (parsed.second.isNotEmpty()) {
                    lanUrlInput.setText(parsed.first)
                    lanTokenInput.setText(parsed.second)
                }
            }
        })

        lanAutoSwitch = Switch(ctx).apply {
            setOnCheckedChangeListener { _, isChecked ->
                if (!suppressLanSwitch) callbacks.onToggleLanAutoSync(isChecked)
            }
        }
        val lanAutoRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(
                UiHelpers.makeLabel(ctx, "Instant auto-sync (~2s) when PC is reachable", sizeSp = 12.5f).apply {
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
                },
            )
            addView(lanAutoSwitch)
        }

        lanStatusText = UiHelpers.makeLabel(ctx, "", sizeSp = 12f, colorRes = R.color.ink_muted)
        val lanBtnRow = LinearLayout(ctx).apply { orientation = LinearLayout.HORIZONTAL }
        lanBtnRow.addView(
            UiHelpers.makeButton(ctx, "Save & Sync with PC", R.drawable.bg_btn_primary) {
                callbacks.onSaveAndSyncLan(lanUrlInput.text.toString(), lanTokenInput.text.toString())
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.4f).apply {
                    marginEnd = UiHelpers.dp(ctx, 8)
                }
            },
        )
        lanBtnRow.addView(
            UiHelpers.makeButton(ctx, "Clear", R.drawable.bg_btn_secondary) {
                lanPairInput.setText("")
                lanUrlInput.setText("")
                lanTokenInput.setText("")
                lanStatusText.text = "Cleared LAN config"
                callbacks.onClearLan()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.8f)
            },
        )

        lanCard.addView(lHdr)
        lanCard.addView(UiHelpers.space(ctx, heightDp = 6))
        lanCard.addView(
            UiHelpers.makeLabel(
                ctx,
                "Optional sub-2s sync with Copperlit Desktop over Wi-Fi or Tailscale (works offline too).",
                sizeSp = 12f,
                colorRes = R.color.ink_secondary,
            ),
        )
        lanCard.addView(UiHelpers.space(ctx, heightDp = 10))
        lanCard.addView(lanPairInput)
        lanCard.addView(UiHelpers.space(ctx, heightDp = 8))
        lanCard.addView(lanUrlInput)
        lanCard.addView(UiHelpers.space(ctx, heightDp = 8))
        lanCard.addView(lanTokenInput)
        lanCard.addView(UiHelpers.space(ctx, heightDp = 8))
        lanCard.addView(lanAutoRow)
        lanCard.addView(UiHelpers.space(ctx, heightDp = 8))
        lanCard.addView(lanBtnRow)
        lanCard.addView(UiHelpers.space(ctx, heightDp = 6))
        lanCard.addView(lanStatusText)

        col.addView(driveCard)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(lanCard)
        addView(col)
    }

    fun bind(
        drive: StoredDriveAuth,
        lanUrl: String,
        lanToken: String,
        lanOnline: Boolean,
        lanAuto: Boolean,
        lanLastStatus: String,
    ) {
        val ctx = context
        if (drive.isConnected) {
            val fg = UiHelpers.c(ctx, R.color.green)
            driveBadge.text = "Connected"
            driveBadge.setTextColor(fg)
            (driveBadge.background as? GradientDrawable)?.setColor(Color.argb(40, Color.red(fg), Color.green(fg), Color.blue(fg)))
            val modeTxt = if (drive.authMode == GoogleAuth.AUTH_MODE_CUSTOM_OAUTH) "Custom OAuth" else "Google Play"
            driveAccountText.text = if (drive.email.isNotEmpty()) {
                "Signed in as ${drive.email} ($modeTxt · App Data folder)"
            } else {
                "Connected to Google Drive App Data folder ($modeTxt)"
            }
            driveSummaryText.text = when {
                drive.lastError.isNotEmpty() -> "Last error: ${drive.lastError}"
                drive.lastSyncAt.isNotEmpty() -> "Last sync ${drive.lastSyncAt} · ${drive.lastSyncSummary}"
                else -> "Auto-syncing every ~6s & on edits"
            }
            driveSignInBtn.visibility = View.GONE
            driveSyncNowBtn.visibility = View.VISIBLE
            driveDisconnectBtn.visibility = View.VISIBLE
        } else {
            val fg = UiHelpers.c(ctx, R.color.ink_secondary)
            driveBadge.text = "Not Connected"
            driveBadge.setTextColor(fg)
            (driveBadge.background as? GradientDrawable)?.setColor(Color.argb(40, Color.red(fg), Color.green(fg), Color.blue(fg)))
            driveAccountText.text = "1-tap cloud sync across your Android & Desktop using your own private Google Drive."
            driveSummaryText.text = drive.lastError.ifEmpty { "Zero server · Data stays in your Google account" }
            driveSignInBtn.visibility = View.VISIBLE
            driveSyncNowBtn.visibility = View.GONE
            driveDisconnectBtn.visibility = View.GONE
        }
        if (!clientIdInput.hasFocus() && drive.clientId.isNotEmpty() && clientIdInput.text.isEmpty()) {
            clientIdInput.setText(drive.clientId)
        }
        advBox.visibility = if (showAdv) View.VISIBLE else View.GONE

        if (!lanUrlInput.hasFocus() && lanUrl != lanUrlInput.text.toString()) lanUrlInput.setText(lanUrl)
        if (!lanTokenInput.hasFocus() && lanToken != lanTokenInput.text.toString()) lanTokenInput.setText(lanToken)
        suppressLanSwitch = true
        lanAutoSwitch.isChecked = lanAuto
        suppressLanSwitch = false

        val lFg = UiHelpers.c(
            ctx,
            when {
                lanOnline -> R.color.green
                lanUrl.isNotEmpty() && lanToken.isNotEmpty() -> R.color.copper
                else -> R.color.ink_secondary
            },
        )
        lanBadge.text = when {
            lanOnline -> "Live"
            lanUrl.isNotEmpty() && lanToken.isNotEmpty() -> "Saved"
            else -> "Off"
        }
        lanBadge.setTextColor(lFg)
        (lanBadge.background as? GradientDrawable)?.setColor(Color.argb(40, Color.red(lFg), Color.green(lFg), Color.blue(lFg)))
        if (lanLastStatus.isNotEmpty()) lanStatusText.text = lanLastStatus
    }

    fun setDriveStatusLine(msg: String) {
        driveSummaryText.text = msg
    }

    fun setLanStatusLine(msg: String) {
        lanStatusText.text = msg
    }
}

package com.copperlit.app.ui.widgets

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.os.Handler
import android.os.Looper
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import com.copperlit.app.R
import com.copperlit.app.sync.GoogleAuth
import com.copperlit.app.sync.StoredDriveAuth
import com.copperlit.app.ui.common.UiHelpers

class DriveSyncView(
    context: Context,
    private val callbacks: Callbacks,
) : LinearLayout(context) {

    interface Callbacks {
        fun onSignInGooglePlay()
        fun onSignInGoogleCustom(clientId: String, clientSecret: String)
        fun onSyncDriveNow()
        fun onDisconnectDrive()
    }

    private val driveBadgePill: LinearLayout
    private val driveBadgeDot: View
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
    private var disconnectArmed = false

    private val handler = Handler(Looper.getMainLooper())
    private val resetDisconnectConfirm = Runnable {
        disconnectArmed = false
        driveDisconnectBtn.text = "Disconnect"
        driveDisconnectBtn.setBackgroundResource(R.drawable.bg_btn_secondary)
    }

    init {
        val ctx = context
        val driveCard = UiHelpers.makeCard(ctx, padDp = 15)
        val dHdr = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val dTitle = UiHelpers.makeLabel(ctx, "Google Drive Sync", sizeSp = 16f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        driveBadgeDot = UiHelpers.makeDot(ctx, UiHelpers.c(ctx, R.color.ink_muted), sizeDp = 7)
        driveBadge = UiHelpers.makeLabel(ctx, "Off", sizeSp = 11.5f, colorRes = R.color.ink_secondary, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginStart = UiHelpers.dp(ctx, 6) }
        }
        driveBadgePill = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(UiHelpers.dp(ctx, 10), UiHelpers.dp(ctx, 4), UiHelpers.dp(ctx, 10), UiHelpers.dp(ctx, 4))
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(ctx, 999).toFloat()
                setColor(Color.argb(40, 125, 139, 158))
            }
            addView(driveBadgeDot)
            addView(driveBadge)
        }
        dHdr.addView(dTitle)
        dHdr.addView(driveBadgePill)

        driveAccountText = UiHelpers.makeLabel(
            ctx,
            "Keeps problems, timer & study sessions synced privately in your own Google Drive App Data folder.",
            sizeSp = 12.5f,
            colorRes = R.color.ink_secondary,
        )
        driveSummaryText = UiHelpers.makeLabel(ctx, "", sizeSp = 12f, colorRes = R.color.ink_muted).apply {
            visibility = View.GONE
        }

        val dBtnRow = LinearLayout(ctx).apply { orientation = LinearLayout.HORIZONTAL }
        driveSignInBtn = UiHelpers.makeButton(ctx, "Sign in with Google Drive", R.drawable.bg_btn_primary) {
            callbacks.onSignInGooglePlay()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        driveSyncNowBtn = UiHelpers.makeButton(
            ctx,
            "Sync Now",
            R.drawable.bg_btn_primary,
            iconRes = R.drawable.ic_sync,
            iconSizeDp = 16,
        ) {
            callbacks.onSyncDriveNow()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        driveDisconnectBtn = UiHelpers.makeButton(ctx, "Disconnect", R.drawable.bg_btn_secondary) {
            if (!disconnectArmed) {
                UiHelpers.hapticTick(driveDisconnectBtn)
                disconnectArmed = true
                driveDisconnectBtn.text = "Tap to confirm"
                driveDisconnectBtn.setBackgroundResource(R.drawable.bg_btn_danger)
                handler.removeCallbacks(resetDisconnectConfirm)
                handler.postDelayed(resetDisconnectConfirm, 3000L)
            } else {
                handler.removeCallbacks(resetDisconnectConfirm)
                resetDisconnectConfirm.run()
                callbacks.onDisconnectDrive()
            }
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f)
        }
        dBtnRow.addView(driveSignInBtn)
        dBtnRow.addView(driveSyncNowBtn)
        dBtnRow.addView(driveDisconnectBtn)

        advToggleBtn = UiHelpers.makeButton(ctx, "Custom OAuth (Self-Host / Dev) ▸", R.drawable.bg_btn_secondary, compact = true) {
            showAdv = !showAdv
            advBox.visibility = if (showAdv) View.VISIBLE else View.GONE
            advToggleBtn.text = if (showAdv) "Custom OAuth (Self-Host / Dev) ▾" else "Custom OAuth (Self-Host / Dev) ▸"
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
        val consoleBtn = UiHelpers.makeButton(
            ctx,
            "Google Cloud Credentials",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_open_external,
            iconSizeDp = 15,
        ) {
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

        orientation = VERTICAL
        addView(driveCard)
    }

    override fun onDetachedFromWindow() {
        handler.removeCallbacks(resetDisconnectConfirm)
        super.onDetachedFromWindow()
    }

    fun bind(drive: StoredDriveAuth) {
        val ctx = context
        handler.removeCallbacks(resetDisconnectConfirm)
        if (disconnectArmed) resetDisconnectConfirm.run()

        if (drive.isConnected) {
            val fg = UiHelpers.c(ctx, R.color.green)
            driveBadge.text = "Connected"
            driveBadge.setTextColor(fg)
            (driveBadgeDot.background as? GradientDrawable)?.setColor(fg)
            UiHelpers.updatePillBg(driveBadgePill, Color.argb(40, Color.red(fg), Color.green(fg), Color.blue(fg)))
            val modeTxt = if (drive.authMode == GoogleAuth.AUTH_MODE_CUSTOM_OAUTH) "Custom OAuth" else "Google Play"
            driveAccountText.text = if (drive.email.isNotEmpty()) {
                "Signed in as ${drive.email} ($modeTxt · App Data folder)"
            } else {
                "Connected to Google Drive App Data folder ($modeTxt)"
            }
            val summary = when {
                drive.lastError.isNotEmpty() -> "Last error: ${drive.lastError}"
                drive.lastSyncAt.isNotEmpty() -> "Last sync ${drive.lastSyncAt} · ${drive.lastSyncSummary}"
                else -> "Syncs automatically while Copperlit is open"
            }
            setStatusLine(summary)
            driveSignInBtn.visibility = View.GONE
            driveSyncNowBtn.visibility = View.VISIBLE
            driveDisconnectBtn.visibility = View.VISIBLE
        } else {
            val fg = UiHelpers.c(ctx, R.color.ink_secondary)
            driveBadge.text = "Not Connected"
            driveBadge.setTextColor(fg)
            (driveBadgeDot.background as? GradientDrawable)?.setColor(UiHelpers.c(ctx, R.color.ink_muted))
            UiHelpers.updatePillBg(driveBadgePill, Color.argb(40, Color.red(fg), Color.green(fg), Color.blue(fg)))
            driveAccountText.text = "Sync study data between this phone and Desktop through Google Drive."
            setStatusLine(drive.lastError)
            driveSignInBtn.visibility = View.VISIBLE
            driveSyncNowBtn.visibility = View.GONE
            driveDisconnectBtn.visibility = View.GONE
        }
        if (!clientIdInput.hasFocus() && drive.clientId.isNotEmpty() && clientIdInput.text.isEmpty()) {
            clientIdInput.setText(drive.clientId)
        }
        advBox.visibility = if (showAdv) View.VISIBLE else View.GONE
        advToggleBtn.text = if (showAdv) "Custom OAuth (Self-Host / Dev) ▾" else "Custom OAuth (Self-Host / Dev) ▸"
    }

    fun setStatusLine(message: String) {
        driveSummaryText.text = message
        driveSummaryText.visibility = if (message.isBlank()) View.GONE else View.VISIBLE
    }
}
